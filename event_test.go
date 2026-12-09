package dbr

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/gocraft/dbr/v2/dialect"
	"github.com/stretchr/testify/require"
)

type testTraceReceiver struct {
	NullEventReceiver
	started           []struct{ eventName, query string }
	errored, finished int
}

func (t *testTraceReceiver) SpanStart(ctx context.Context, eventName, query string) context.Context {
	t.started = append(t.started, struct{ eventName, query string }{eventName, query})
	return ctx
}
func (t *testTraceReceiver) SpanError(ctx context.Context, err error) { t.errored++ }
func (t *testTraceReceiver) SpanFinish(ctx context.Context)           { t.finished++ }

type recordingReceiver struct {
	NullEventReceiver
	unsafe      bool
	records     []string
	errors      []error
	statements  []string
	finished    int
	replacement error
	optionReads int
	flipOnStart bool
	flipOnError bool
}

func (r *recordingReceiver) UnsafeQueryDiagnostics() bool {
	r.optionReads++
	return r.unsafe
}
func (r *recordingReceiver) EventErr(event string, err error) error {
	r.records = append(r.records, event, err.Error())
	r.errors = append(r.errors, err)
	if r.flipOnError {
		r.unsafe = !r.unsafe
	}
	if r.replacement != nil {
		return r.replacement
	}
	return err
}
func (r *recordingReceiver) EventErrKv(event string, err error, fields map[string]string) error {
	r.records = append(r.records, fmt.Sprint(fields))
	return r.EventErr(event, err)
}
func (r *recordingReceiver) TimingKv(event string, ns int64, fields map[string]string) {
	r.records = append(r.records, event, fmt.Sprint(fields))
}
func (r *recordingReceiver) SpanStart(ctx context.Context, event, query string) context.Context {
	r.records = append(r.records, event, query)
	r.statements = append(r.statements, query)
	if r.flipOnStart {
		r.unsafe = !r.unsafe
	}
	return ctx
}
func (r *recordingReceiver) SpanError(ctx context.Context, err error) {
	r.records = append(r.records, err.Error())
	r.errors = append(r.errors, err)
}
func (r *recordingReceiver) SpanFinish(ctx context.Context) { r.finished++ }

type diagnosticValuer struct {
	calls *int
	value driver.Value
	err   error
}

func (v diagnosticValuer) Value() (driver.Value, error) {
	*v.calls++
	return v.value, v.err
}

func TestQueryDiagnostics(t *testing.T) {
	const secret = "sentinel-private-value"
	for _, unsafe := range []bool{false, true} {
		for _, flip := range []bool{false, true} {
			for _, path := range []string{"Exec", "Load", "Rows", "Iterate"} {
				for _, failure := range []string{"none", "interpolate", "database", "count"} {
					t.Run(fmt.Sprintf("unsafe=%t/flip=%t/%s/%s", unsafe, flip, path, failure), func(t *testing.T) {
						db, mock, err := sqlmock.New()
						require.NoError(t, err)
						defer db.Close()
						receiver := &recordingReceiver{unsafe: unsafe, flipOnStart: flip, flipOnError: flip}
						sess := (&Connection{DB: db, Dialect: dialect.MySQL, EventReceiver: receiver}).NewSession(nil)
						query := "SELECT ?"
						if path == "Exec" {
							query = "INSERT INTO secrets (value) VALUES (?)"
						}
						original := errors.New("driver details: " + secret)
						calls := 0
						var value interface{} = secret
						if failure == "interpolate" {
							value = diagnosticValuer{calls: &calls, err: original}
						} else if failure == "count" {
							query += ", ?"
							original = ErrPlaceholderCount
						} else {
							expected := regexp.QuoteMeta(strings.Replace(query, "?", "'"+secret+"'", 1))
							if path == "Exec" {
								expectation := mock.ExpectExec(expected)
								if failure == "database" {
									expectation.WillReturnError(original)
								} else {
									expectation.WillReturnResult(sqlmock.NewResult(1, 1))
								}
							} else {
								expectation := mock.ExpectQuery(expected)
								if failure == "database" {
									expectation.WillReturnError(original)
								} else {
									expectation.WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(secret))
								}
							}
						}
						switch path {
						case "Exec":
							_, err = sess.InsertBySql(query, value).Exec()
						case "Load":
							var values []string
							_, err = sess.SelectBySql(query, value).Load(&values)
							if failure == "none" {
								require.Equal(t, []string{secret}, values)
							}
						case "Rows":
							rows, rowsErr := sess.SelectBySql(query, value).Rows()
							err = rowsErr
							if rows != nil {
								require.NoError(t, rows.Close())
							}
						case "Iterate":
							it, iterateErr := sess.SelectBySql(query, value).Iterate()
							err = iterateErr
							if it != nil {
								require.NoError(t, it.Close())
							}
						}
						if failure == "none" {
							require.NoError(t, err)
						} else {
							require.ErrorIs(t, err, original)
						}
						if failure == "interpolate" || failure == "count" {
							if failure == "interpolate" {
								require.Equal(t, 1, calls)
							}
							require.Empty(t, receiver.statements)
						} else {
							statement := query
							if unsafe {
								statement = strings.Replace(query, "?", "'"+secret+"'", 1)
							}
							require.Equal(t, []string{statement}, receiver.statements)
							require.Equal(t, 1, receiver.finished)
							require.Contains(t, strings.Join(receiver.records, "\n"), "sql:"+statement)
						}
						recorded := strings.Join(receiver.records, "\n")
						require.Equal(t, 1, receiver.optionReads)
						if unsafe {
							require.Contains(t, recorded, secret)
						} else {
							require.NotContains(t, recorded, secret)
							for _, reported := range receiver.errors {
								require.False(t, errors.Is(reported, original))
								require.Nil(t, errors.Unwrap(reported))
							}
						}
						require.NoError(t, mock.ExpectationsWereMet())
					})
				}
			}
		}
	}
}

func TestQueryDiagnosticsScanErrors(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		t.Run(fmt.Sprint(unsafe), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			receiver := &recordingReceiver{unsafe: unsafe, flipOnStart: true, flipOnError: true}
			sess := (&Connection{DB: db, Dialect: dialect.MySQL, EventReceiver: receiver}).NewSession(nil)
			mock.ExpectQuery("SELECT 'sentinel-secret'").
				WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow("sentinel-secret"))
			var values []int
			_, err = sess.SelectBySql("SELECT ?", "sentinel-secret").Load(&values)
			require.Error(t, err)
			require.Contains(t, err.Error(), "sentinel-secret")
			require.Equal(t, unsafe, strings.Contains(strings.Join(receiver.records, "\n"), "sentinel-secret"))
			require.Equal(t, 1, receiver.optionReads)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestQueryDiagnosticsNestedValues(t *testing.T) {
	for _, d := range []Dialect{dialect.MySQL, dialect.PostgreSQL, dialect.SQLite3, dialect.MSSQL} {
		t.Run(fmt.Sprintf("%T", d), func(t *testing.T) {
			calls, builds := 0, 0
			value := diagnosticValuer{calls: &calls, value: "sentinel-secret"}
			builder := BuildFunc(func(d Dialect, buf Buffer) error {
				builds++
				return Select("id").From("secrets").
					Where(And(Eq("value", value), Eq("ids", []string{"sentinel-secret", "other"}),
						Like("pattern", "%sentinel-secret%", "sentinel-escape"),
						NotLike("other", "%sentinel-secret%"))).
					Where("binary = ?", []byte("sentinel-secret")).Build(d, buf)
			})
			i := queryInterpolator(d, false)
			require.NoError(t, i.encodePlaceholder(builder, true))
			require.Equal(t, 1, calls)
			require.Equal(t, 1, builds)
			require.Contains(t, i.String(), "sentinel-secret")
			require.NotContains(t, i.diagnosticQuery(), "sentinel")
			require.Contains(t, i.diagnosticQuery(), " LIKE ? ESCAPE ?")
			require.Contains(t, i.diagnosticQuery(), " NOT LIKE ?")
			require.Equal(t, []interface{}{[]byte("sentinel-secret")}, i.Value())
			legacyCalls := 0
			legacy := queryInterpolator(d, true)
			require.NoError(t, legacy.encodePlaceholder(Select("id").From("secrets").
				Where(Eq("value", diagnosticValuer{calls: &legacyCalls, value: "sentinel-secret"})), true))
			require.Equal(t, 1, legacyCalls)
			require.Equal(t, legacy.String(), legacy.diagnosticQuery())
		})
	}
}

func TestQueryDiagnosticsErrorReplacement(t *testing.T) {
	original, replacement := errors.New("original"), errors.New("replacement")
	for _, unsafe := range []bool{false, true} {
		receiver := &recordingReceiver{unsafe: unsafe, replacement: replacement}
		got := diagnosticError(receiver, "dbr.exec.exec", original, kvs{"sql": "SELECT ?"}, unsafe)
		if unsafe {
			require.Same(t, replacement, got)
		} else {
			require.Same(t, original, got)
		}
	}
}

func TestQueryDiagnosticsPartialInterpolation(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		receiver := &recordingReceiver{unsafe: unsafe}
		i := queryInterpolator(dialect.MySQL, unsafe)
		err := i.encodePlaceholder(Expr("SELECT ?, ?, ?", "sentinel-text", []byte("sentinel-binary")), true)
		require.ErrorIs(t, err, ErrPlaceholderCount)
		require.Same(t, err, interpolationError(receiver, "dbr.select.interpolate", err, i, unsafe))
		recorded := strings.Join(receiver.records, "\n")
		if unsafe {
			require.Contains(t, recorded, "sentinel-text")
			require.Contains(t, recorded, fmt.Sprint([]byte("sentinel-binary")))
		} else {
			require.NotContains(t, recorded, "sentinel")
			require.NotContains(t, recorded, "args:")
			require.Contains(t, recorded, "sql:SELECT ?, ?")
		}
	}
}

func TestQueryDiagnosticsLikeCompatibility(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		t.Run(fmt.Sprint(unsafe), func(t *testing.T) {
			receiver := &recordingReceiver{unsafe: unsafe}
			conn, err := Open("sqlite3", ":memory:", receiver)
			require.NoError(t, err)
			defer conn.Close()
			_, err = conn.Exec("CREATE TABLE patterns (value TEXT)")
			require.NoError(t, err)
			_, err = conn.Exec("INSERT INTO patterns VALUES ('a_b'), ('aXb'), ('??')")
			require.NoError(t, err)
			sess := conn.NewSession(nil)
			for _, test := range []struct {
				condition Builder
				want      []string
				sql       string
			}{
				{Like("value", "a??_b", "??"), []string{"a_b"}, "LIKE 'a?_b' ESCAPE '?'"},
				{NotLike("value", "a??_b", "??"), []string{"??", "aXb"}, "NOT LIKE 'a?_b' ESCAPE '?'"},
				{Like("value", "????"), []string{"??"}, "LIKE '??'"},
			} {
				var values []string
				_, err := sess.Select("value").From("patterns").
					Where(test.condition).OrderAsc("value").Load(&values)
				require.NoError(t, err)
				require.Equal(t, test.want, values)
				if unsafe {
					require.Contains(t, receiver.statements[len(receiver.statements)-1], test.sql)
				} else {
					require.Contains(t, receiver.statements[len(receiver.statements)-1], "LIKE ?")
				}
			}
			for _, cond := range []Builder{
				Like("value", "sentinel-secret?"), NotLike("value", "sentinel-secret???"),
				Like("value", "sentinel-secret", "?"), NotLike("value", "sentinel-secret", "???"),
			} {
				receiver.records = nil
				_, err := sess.Select("value").From("patterns").Where(cond).
					Where("value <> ?", "unrelated-sentinel-secret").Rows()
				require.ErrorIs(t, err, ErrPlaceholderCount)
				if !unsafe {
					require.NotContains(t, strings.Join(receiver.records, "\n"), "sentinel-secret")
				}
			}
		})
	}
}

func TestQueryDiagnosticsTransactionErrors(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		for _, operation := range []string{"begin", "commit", "rollback", "defer"} {
			t.Run(fmt.Sprintf("%t/%s", unsafe, operation), func(t *testing.T) {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				defer db.Close()
				receiver := &recordingReceiver{unsafe: unsafe}
				sess := (&Connection{DB: db, Dialect: dialect.MySQL, EventReceiver: receiver}).NewSession(nil)
				original := errors.New("sentinel-secret")
				if operation == "begin" {
					mock.ExpectBegin().WillReturnError(original)
					_, err = sess.Begin()
				} else {
					mock.ExpectBegin()
					tx, beginErr := sess.Begin()
					require.NoError(t, beginErr)
					if operation == "commit" {
						mock.ExpectCommit().WillReturnError(original)
						err = tx.Commit()
					} else {
						mock.ExpectRollback().WillReturnError(original)
						if operation == "defer" {
							tx.RollbackUnlessCommitted()
						} else {
							err = tx.Rollback()
						}
					}
				}
				if operation != "defer" {
					require.Same(t, original, err)
				}
				require.Equal(t, unsafe, strings.Contains(strings.Join(receiver.records, "\n"), "sentinel-secret"))
				require.NoError(t, mock.ExpectationsWereMet())
			})
		}
	}
}

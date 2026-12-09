package dbr

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/denisenkom/go-mssqldb"
	_ "github.com/go-sql-driver/mysql"
	"github.com/gocraft/dbr/v2/dialect"
	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

//
// Test helpers
//

// Integration backends are selected with DBR_TEST_BACKENDS, a comma-separated
// list of mysql, postgres, sqlite3 and mssql, or "all". When it is unset,
// SQLite (in-memory) runs plus every backend whose DSN variable is set.
// A selected or configured backend that is missing or unreachable fails the
// run instead of being skipped. See CONTRIBUTING.md.
const testBackendsEnv = "DBR_TEST_BACKENDS"

var (
	mysqlDSN    = os.Getenv("DBR_TEST_MYSQL_DSN")
	postgresDSN = os.Getenv("DBR_TEST_POSTGRES_DSN")
	sqlite3DSN  = ":memory:"
	mssqlDSN    = os.Getenv("DBR_TEST_MSSQL_DSN")
)

type testBackend struct {
	name    string
	driver  string
	dsn     string
	dsnEnv  string
	session **Session
}

var testBackends = []testBackend{
	{name: "mysql", driver: "mysql", dsn: mysqlDSN, dsnEnv: "DBR_TEST_MYSQL_DSN", session: &mysqlSession},
	{name: "postgres", driver: "postgres", dsn: postgresDSN, dsnEnv: "DBR_TEST_POSTGRES_DSN", session: &postgresSession},
	{name: "sqlite3", driver: "sqlite3", dsn: sqlite3DSN, session: &sqlite3Session},
	{name: "mssql", driver: "mssql", dsn: mssqlDSN, dsnEnv: "DBR_TEST_MSSQL_DSN", session: &mssqlSession},
}

func createSession(driver, dsn string) *Session {
	conn, err := Open(driver, dsn, &testTraceReceiver{})
	if err != nil {
		panic(err)
	}
	return conn.NewSession(nil)
}

// Sessions for unselected backends are nil; tests that target one backend
// directly must call requireSession.
var (
	mysqlSession          *Session
	postgresSession       *Session
	postgresBinarySession *Session
	sqlite3Session        *Session
	mssqlSession          *Session

	// all selected test sessions, in a stable order
	testSession []*Session
)

func TestMain(m *testing.M) {
	if err := setupTestBackends(); err != nil {
		fmt.Fprintf(os.Stderr, "dbr test setup: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	closeTestSessions()
	os.Exit(code)
}

func selectedTestBackends() (map[string]bool, error) {
	return parseTestBackends(os.Getenv(testBackendsEnv))
}

func parseTestBackends(raw string) (map[string]bool, error) {
	selected := map[string]bool{}
	if raw == "" {
		for _, b := range testBackends {
			if b.dsnEnv == "" || b.dsn != "" {
				selected[b.name] = true
			}
		}
		return selected, nil
	}
	known := map[string]bool{}
	for _, b := range testBackends {
		known[b.name] = true
	}
	for _, name := range strings.Split(raw, ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		switch {
		case name == "":
		case name == "all":
			for n := range known {
				selected[n] = true
			}
		case known[name]:
			selected[name] = true
		default:
			return nil, fmt.Errorf("%s: unknown backend %q (want mysql, postgres, sqlite3, mssql or all)", testBackendsEnv, name)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("%s=%q names no backends (want mysql, postgres, sqlite3, mssql or all)", testBackendsEnv, raw)
	}
	return selected, nil
}

func setupTestBackends() error {
	selected, err := selectedTestBackends()
	if err != nil {
		return err
	}
	var names []string
	for _, b := range testBackends {
		if !selected[b.name] {
			continue
		}
		if b.dsn == "" {
			return fmt.Errorf("backend %s selected but %s is not set", b.name, b.dsnEnv)
		}
		sess := createSession(b.driver, b.dsn)
		if err := pingTestSession(sess); err != nil {
			return fmt.Errorf("backend %s selected but unreachable: %w", b.name, err)
		}
		*b.session = sess
		testSession = append(testSession, sess)
		names = append(names, b.name)
	}
	if postgresSession != nil {
		postgresBinarySession = createSession("postgres", postgresDSN+"&binary_parameters=yes")
	}
	fmt.Fprintf(os.Stderr, "dbr test backends: %s\n", strings.Join(names, ","))
	return nil
}

func pingTestSession(sess *Session) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return sess.PingContext(ctx)
}

func closeTestSessions() {
	for _, sess := range append(testSession, postgresBinarySession) {
		if sess != nil {
			sess.Close()
		}
	}
}

// requireSession skips a test that targets a single backend when that backend
// was not selected.
func requireSession(tb testing.TB, sess *Session) {
	tb.Helper()
	if sess == nil {
		tb.Skipf("backend not selected; set %s (see CONTRIBUTING.md)", testBackendsEnv)
	}
}

func TestParseTestBackends(t *testing.T) {
	for _, raw := range []string{",", " , ", " "} {
		_, err := parseTestBackends(raw)
		require.Error(t, err, "selector %q", raw)
	}

	selected, err := parseTestBackends(" MySQL, ,sqlite3 ")
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"mysql": true, "sqlite3": true}, selected)

	selected, err = parseTestBackends("")
	require.NoError(t, err)
	require.True(t, selected["sqlite3"])
}

type dbrPerson struct {
	Id    int64
	Name  string
	Email string
}

type nullTypedRecord struct {
	Id         int64
	StringVal  NullString
	Int64Val   NullInt64
	Float64Val NullFloat64
	TimeVal    NullTime
	BoolVal    NullBool
}

func testSessionName(sess *Session) string {
	switch sess.Dialect {
	case dialect.MySQL:
		return "MySQL"
	case dialect.PostgreSQL:
		return "PostgreSQL"
	case dialect.SQLite3:
		return "SQLite3"
	case dialect.MSSQL:
		return "MSSQL"
	}
	return ""
}

func reset(t *testing.T, sess *Session) {
	autoIncrementType := "serial PRIMARY KEY"
	boolType := "bool"
	datetimeType := "timestamp"

	switch sess.Dialect {
	case dialect.SQLite3:
		autoIncrementType = "integer PRIMARY KEY"
	case dialect.MSSQL:
		autoIncrementType = "integer IDENTITY PRIMARY KEY"
		boolType = "BIT"
		datetimeType = "datetime"
	}
	for _, v := range []string{
		`DROP TABLE IF EXISTS dbr_people`,
		fmt.Sprintf(`CREATE TABLE dbr_people (
			id %s,
			name varchar(255) NOT NULL,
			email varchar(255)
		)`, autoIncrementType),

		`DROP TABLE IF EXISTS null_types`,
		fmt.Sprintf(`CREATE TABLE null_types (
			id %s,
			string_val varchar(255) NULL,
			int64_val integer NULL,
			float64_val float NULL,
			time_val %s NULL,
			bool_val %s NULL
		)`, autoIncrementType, datetimeType, boolType),
	} {
		_, err := sess.Exec(v)
		require.NoError(t, err)
	}
	// clear test data collected by testTraceReceiver
	sess.EventReceiver = &testTraceReceiver{}
}

func TestBasicCRUD(t *testing.T) {
	for _, sess := range testSession {
		reset(t, sess)

		jonathan := dbrPerson{
			Name:  "jonathan",
			Email: "jonathan@uservoice.com",
		}
		insertColumns := []string{"name", "email"}
		if sess.Dialect == dialect.PostgreSQL {
			jonathan.Id = 1
			insertColumns = []string{"id", "name", "email"}
		}
		if sess.Dialect == dialect.MSSQL {
			jonathan.Id = 1
		}

		// insert
		result, err := sess.InsertInto("dbr_people").Columns(insertColumns...).Record(&jonathan).Exec()
		require.NoError(t, err)

		rowsAffected, err := result.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), rowsAffected)

		require.True(t, jonathan.Id > 0)
		// select
		var people []dbrPerson
		count, err := sess.Select("*").From("dbr_people").Where(Eq("id", jonathan.Id)).Load(&people)
		require.NoError(t, err)
		require.Equal(t, 1, count)
		require.Equal(t, jonathan.Id, people[0].Id)
		require.Equal(t, jonathan.Name, people[0].Name)
		require.Equal(t, jonathan.Email, people[0].Email)

		// select id
		ids, err := sess.Select("id").From("dbr_people").ReturnInt64s()
		require.NoError(t, err)
		require.Equal(t, 1, len(ids))

		// select id limit
		ids, err = sess.Select("id").From("dbr_people").Limit(1).ReturnInt64s()
		require.NoError(t, err)
		require.Equal(t, 1, len(ids))

		// update
		result, err = sess.Update("dbr_people").Where(Eq("id", jonathan.Id)).Set("name", "jonathan1").Exec()
		require.NoError(t, err)

		rowsAffected, err = result.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), rowsAffected)

		var n NullInt64
		err = sess.Select("count(*)").From("dbr_people").Where("name = ?", "jonathan1").LoadOne(&n)
		require.NoError(t, err)
		require.Equal(t, int64(1), n.Int64)

		// delete
		result, err = sess.DeleteFrom("dbr_people").Where(Eq("id", jonathan.Id)).Exec()
		require.NoError(t, err)

		rowsAffected, err = result.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), rowsAffected)

		// select id
		ids, err = sess.Select("id").From("dbr_people").ReturnInt64s()
		require.NoError(t, err)
		require.Equal(t, 0, len(ids))
	}
}

func TestTimeout(t *testing.T) {
	// A 1ns Timeout races statement completion: a fast statement can finish
	// before the deadline timer fires, so this test fails intermittently on
	// every backend. Quarantined until austintaylor/dbr#7 makes it deterministic.
	if os.Getenv("DBR_TEST_RACY_TIMEOUT") == "" {
		t.Skip("racy 1ns deadline test quarantined (austintaylor/dbr#7); set DBR_TEST_RACY_TIMEOUT=1 to run")
	}
	ran := false
	defer func() {
		if !ran {
			t.Skip("no timeout-capable backend selected (mysql or postgres)")
		}
	}()
	for _, b := range testBackends {
		// MSSQL and in-process SQLite are excluded from this test.
		if b.name == "mssql" || b.name == "sqlite3" || *b.session == nil {
			continue
		}
		ran = true
		sess := createSession(b.driver, b.dsn)
		t.Cleanup(func() { sess.Close() })
		reset(t, sess)

		// session op timeout
		sess.Timeout = time.Nanosecond
		var people []dbrPerson
		_, err := sess.Select("*").From("dbr_people").Load(&people)
		require.Equal(t, context.DeadlineExceeded, err)
		require.Equal(t, 1, sess.EventReceiver.(*testTraceReceiver).errored)

		_, err = sess.InsertInto("dbr_people").Columns("name", "email").Values("test", "test@test.com").Exec()
		require.Equal(t, context.DeadlineExceeded, err)
		require.Equal(t, 2, sess.EventReceiver.(*testTraceReceiver).errored)

		_, err = sess.Update("dbr_people").Set("name", "test1").Exec()
		require.Equal(t, context.DeadlineExceeded, err)
		require.Equal(t, 3, sess.EventReceiver.(*testTraceReceiver).errored)

		_, err = sess.DeleteFrom("dbr_people").Exec()
		require.Equal(t, context.DeadlineExceeded, err)
		require.Equal(t, 4, sess.EventReceiver.(*testTraceReceiver).errored)

		// tx op timeout
		sess.Timeout = 0
		tx, err := sess.Begin()
		require.NoError(t, err)
		defer tx.RollbackUnlessCommitted()
		tx.Timeout = time.Nanosecond

		_, err = tx.Select("*").From("dbr_people").Load(&people)
		require.Equal(t, context.DeadlineExceeded, err)

		_, err = tx.InsertInto("dbr_people").Columns("name", "email").Values("test", "test@test.com").Exec()
		require.Equal(t, context.DeadlineExceeded, err)

		_, err = tx.Update("dbr_people").Set("name", "test1").Exec()
		require.Equal(t, context.DeadlineExceeded, err)

		_, err = tx.DeleteFrom("dbr_people").Exec()
		require.Equal(t, context.DeadlineExceeded, err)
	}
}

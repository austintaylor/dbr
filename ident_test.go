package dbr

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/gocraft/dbr/v2/dialect"
	"github.com/stretchr/testify/require"
)

func TestIdentifierBuilders(t *testing.T) {
	for _, d := range []struct {
		name  string
		quote string
		Dialect
	}{
		{"MySQL", "`", dialect.MySQL},
		{"PostgreSQL", `"`, dialect.PostgreSQL},
		{"SQLite3", `"`, dialect.SQLite3},
		{"MSSQL", `"`, dialect.MSSQL},
	} {
		t.Run(d.name, func(t *testing.T) {
			q := d.quote
			for _, test := range []struct {
				builder Builder
				want    string
			}{
				{I("schema.table"), q + "schema" + q + "." + q + "table" + q},
				{Ident{"schema", "table.name"}, q + "schema" + q + "." + q + "table.name" + q},
				{I("a" + q).As("alias." + q), q + "a" + q + q + q + " AS " + q + "alias." + q + q + q},
				{Ident{"table.name"}.As("result"), q + "table.name" + q + " AS " + q + "result" + q},
				{Eq("a", Ident{"b"}), q + "a" + q + " = " + q + "b" + q},
				{Neq("a", Ident{"b"}), q + "a" + q + " != " + q + "b" + q},
				{Case(When(Eq("a", 1), 2)).As("result." + q), "CASE WHEN (" + q + "a" + q + " = 1) THEN 2 END AS " + q + "result." + q + q + q},
				{Select("COUNT(*)").As("count.total"), "(SELECT COUNT(*)) AS " + q + "count.total" + q},
			} {
				got, err := InterpolateForDialect("?", []interface{}{test.builder}, d.Dialect)
				require.NoError(t, err)
				require.Equal(t, test.want, got)
			}
		})
	}
}

// Embedding the interface exposes only the pre-existing Dialect methods.
type legacyIdentifierDialect struct{ Dialect }

func TestIdentifierCustomDialect(t *testing.T) {
	d := legacyIdentifierDialect{dialect.SQLite3}
	got, err := InterpolateForDialect("?", []interface{}{Ident{"schema", "table"}}, d)
	require.NoError(t, err)
	require.Equal(t, `"schema"."table"`, got)

	_, err = InterpolateForDialect("?", []interface{}{Ident{"table.name"}}, d)
	require.Error(t, err)
	require.Contains(t, err.Error(), "does not support literal dots")
	for _, builder := range []Builder{Ident{}, Ident(nil), Eq("a", Ident{}), Neq("a", Ident(nil))} {
		_, err = InterpolateForDialect("?", []interface{}{builder}, d)
		require.Error(t, err)
		require.Contains(t, err.Error(), "requires at least one component")
	}
	_, err = InterpolateForDialect("?", []interface{}{Case(Else(1)).As("result.name")}, d)
	require.Error(t, err)
	require.Contains(t, err.Error(), "does not support literal dots")
}

func TestIdentifierCRUD(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)

	table, column := `table"; DROP TABLE sentinel; --`, `column"; --`
	conn := &Connection{DB: db, Dialect: dialect.SQLite3, EventReceiver: &NullEventReceiver{}}
	sess := conn.NewSession(nil)
	_, err = db.Exec(`CREATE TABLE sentinel (id INTEGER)`)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE ` + dialect.SQLite3.QuoteIdent(table) + ` (` + dialect.SQLite3.QuoteIdent(column) + ` TEXT)`)
	require.NoError(t, err)
	_, err = sess.InsertInto(table).Columns(column).Values("before").Exec()
	require.NoError(t, err)
	_, err = sess.Update(table).Set(column, "after").Where(Eq(column, "before")).Exec()
	require.NoError(t, err)

	var value string
	err = sess.Select(I(column)).From(I(table)).Where(Eq(column, "after")).LoadOne(&value)
	require.NoError(t, err)
	require.Equal(t, "after", value)

	_, err = db.Exec(`SELECT id FROM sentinel`)
	require.NoError(t, err)

	_, err = db.Exec(`CREATE TABLE "dotted.table" ("display.name" TEXT)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO "dotted.table" VALUES ('a'), ('z')`)
	require.NoError(t, err)
	query := sess.Select(Ident{"display.name"}.As("result.name")).From(Ident{"dotted.table"})
	query.Order = append(query.Order, Expr("? DESC", Ident{"display.name"}))
	var names []string
	_, err = query.Load(&names)
	require.NoError(t, err)
	require.Equal(t, []string{"z", "a"}, names)
}

func TestTrustedSQLExpressions(t *testing.T) {
	query := Select("COUNT(*)").From("people AS p").
		Join("teams", "p.team_id = teams.id").
		GroupBy("LOWER(p.name)").OrderAsc("COUNT(*)").
		OrderDesc("MAX(p.id)").OrderBy("MIN(p.id) DESC")
	got, err := InterpolateForDialect("?", []interface{}{query}, dialect.SQLite3)
	require.NoError(t, err)
	require.Equal(t, `SELECT COUNT(*) FROM people AS p JOIN "teams" ON p.team_id = teams.id GROUP BY LOWER(p.name) ORDER BY COUNT(*) ASC, MAX(p.id) DESC, MIN(p.id) DESC`, got)
}

func ExampleIdent() {
	// Only application-owned column names can be selected by a request key.
	columns := map[string]Ident{
		"name":    {"people", "display.name"},
		"created": {"people", "created_at"},
	}
	requestedColumn, requestedDirection := "name", "desc"
	column, ok := columns[requestedColumn]
	if !ok {
		fmt.Println("unsupported column")
		return
	}
	var direction string
	switch requestedDirection {
	case "asc":
		direction = "ASC"
	case "desc":
		direction = "DESC"
	default:
		fmt.Println("unsupported direction")
		return
	}
	query := Select(column).From(I("people"))
	// The template contains only application-owned SQL. Ident quotes the name.
	query.Order = append(query.Order, Expr("? "+direction, column))
	sql, err := InterpolateForDialect("?", []interface{}{query}, dialect.PostgreSQL)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(sql)
	// Output: SELECT "people"."display.name" FROM "people" ORDER BY "people"."display.name" DESC
}

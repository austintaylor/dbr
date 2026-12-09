package dialect

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMySQL(t *testing.T) {
	for _, test := range []struct {
		in   string
		want string
	}{
		{
			in:   "table.col",
			want: "`table`.`col`",
		},
		{
			in:   "col",
			want: "`col`",
		},
	} {
		require.Equal(t, test.want, MySQL.QuoteIdent(test.in))
	}
}

func TestPostgreSQL(t *testing.T) {
	for _, test := range []struct {
		in   string
		want string
	}{
		{
			in:   "table.col",
			want: `"table"."col"`,
		},
		{
			in:   "col",
			want: `"col"`,
		},
	} {
		require.Equal(t, test.want, PostgreSQL.QuoteIdent(test.in))
	}
}

func TestSQLite3(t *testing.T) {
	for _, test := range []struct {
		in   string
		want string
	}{
		{
			in:   "table.col",
			want: `"table"."col"`,
		},
		{
			in:   "col",
			want: `"col"`,
		},
	} {
		require.Equal(t, test.want, SQLite3.QuoteIdent(test.in))
	}
}

func TestMSSQL(t *testing.T) {
	for _, test := range []struct {
		in   string
		want string
	}{
		{
			in:   "table.col",
			want: `"table"."col"`,
		},
		{
			in:   "col",
			want: `"col"`,
		},
	} {
		require.Equal(t, test.want, MSSQL.QuoteIdent(test.in))
	}
}

func TestIdentifierEscaping(t *testing.T) {
	for _, d := range []struct {
		name  string
		quote string
		ident func(string) string
		part  func(string) string
	}{
		{"MySQL", "`", MySQL.QuoteIdent, MySQL.QuoteIdentPart},
		{"PostgreSQL", `"`, PostgreSQL.QuoteIdent, PostgreSQL.QuoteIdentPart},
		{"SQLite3", `"`, SQLite3.QuoteIdent, SQLite3.QuoteIdentPart},
		{"MSSQL", `"`, MSSQL.QuoteIdent, MSSQL.QuoteIdentPart},
	} {
		t.Run(d.name, func(t *testing.T) {
			q := d.quote
			for _, test := range []struct {
				in   string
				want string
			}{
				{"schema.table.column", q + "schema" + q + "." + q + "table" + q + "." + q + "column" + q},
				{"a" + q + ".b" + q + q, q + "a" + q + q + q + "." + q + "b" + q + q + q + q + q},
				{"x" + q + "; DROP TABLE users; --", q + "x" + q + q + "; DROP TABLE users; --" + q},
				{"", q + q},
			} {
				require.Equal(t, test.want, d.ident(test.in), test.in)
			}
			require.Equal(t, q+"table.name"+q, d.part("table.name"))
			require.Equal(t, q+"a"+q+q+".b"+q, d.part("a"+q+".b"))
		})
	}
}

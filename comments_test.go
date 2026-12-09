package dbr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gocraft/dbr/v2/dialect"
	"github.com/stretchr/testify/require"
)

var commentDialects = []struct {
	name    string
	dialect Dialect
}{
	{"MySQL", dialect.MySQL},
	{"PostgreSQL", dialect.PostgreSQL},
	{"SQLite3", dialect.SQLite3},
	{"MSSQL", dialect.MSSQL},
}

func TestCommentsBuild(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
		want string
	}{
		{"ordinary", "  path/to/resource * label  ", "path/to/resource * label"},
		{"nested", "/* label */", "label"},
		{"overlapping close", "*/*/", ""},
		{"overlapping open", "/*/*", ""},
		{"exposed close", "**//", ""},
		{"exposed open", "//**", ""},
		{"boundary slash", "/", "/"},
		{"boundary star", "*", "*"},
		{"empty", "", ""},
		{"question marks", "why? literal??", "why? literal??"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, d := range commentDialects {
				t.Run(d.name, func(t *testing.T) {
					for _, comments := range []Comments{{test.text}, Comments(nil).Append(test.text)} {
						buf := NewBuffer()
						require.NoError(t, comments.Build(d.dialect, buf))
						require.Equal(t, "/* "+test.want+" */\n", buf.String())
					}
				})
			}
		})
	}
}

func assertCommentSQLStructure(t testing.TB, sql string, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		require.True(t, strings.HasPrefix(sql, "/* "))
		end := strings.Index(sql, "*/")
		require.GreaterOrEqual(t, end, 4)
		require.False(t, strings.Contains(sql[3:end], "/*"))
		require.True(t, strings.HasPrefix(sql[end:], "*/\n"))
		sql = sql[end+3:]
	}
	require.Equal(t, "SELECT 1 WHERE (1 = ?)", sql)
}

func checkCommentSQL(t testing.TB, first, second string) {
	t.Helper()
	for _, d := range commentDialects {
		for _, comments := range []Comments{
			{first, second},
			Comments(nil).Append(first).Append(second),
		} {
			stmt := Select("1").Where("1 = ?", 1)
			stmt.comments = comments
			buf := NewBuffer()
			require.NoError(t, stmt.Build(d.dialect, buf))
			assertCommentSQLStructure(t, buf.String(), len(comments))
		}
	}
}

func TestCommentsSQLStructure(t *testing.T) {
	for _, text := range []string{"*/*/", "/*/*", "**//", "//**", "/", "*", "", "why? literal??\nnext line"} {
		checkCommentSQL(t, text, text)
	}
}

func TestCommentsInterpolate(t *testing.T) {
	for _, d := range commentDialects {
		t.Run(d.name, func(t *testing.T) {
			buf := NewBuffer()
			stmt := Select("1").Where("1 = ?", 1).Comment("why?? literal????")
			require.NoError(t, stmt.Build(d.dialect, buf))
			sql, err := InterpolateForDialect(buf.String(), buf.Value(), d.dialect)
			require.NoError(t, err)
			require.Equal(t, "/* why? literal?? */\nSELECT 1 WHERE (1 = 1)", sql)
		})
	}
}

func FuzzCommentsSQLStructure(f *testing.F) {
	for _, text := range []string{"", "*/*/", "/*/*", "**//", "//**", "/* nested */", "why? literal??", "/\n*"} {
		f.Add(text, text)
	}
	f.Fuzz(func(t *testing.T, first, second string) {
		checkCommentSQL(t, first, second)
	})
}

func TestComments(t *testing.T) {
	for _, test := range []struct {
		name     string
		comments Comments
		expect   string
	}{
		{
			name:     "test comment",
			comments: Comments.Append(nil, "test comment").Append("another comment"),
			expect:   "/* test comment */\n/* another comment */\n",
		},
		{
			name:     "test comment with newline",
			comments: Comments.Append(nil, "test comment\nwith a newline").Append("another comment\nwith a newline"),
			expect:   "/* test comment\nwith a newline */\n/* another comment\nwith a newline */\n",
		},
		{
			name:     "test nested comment removed",
			comments: Comments.Append(nil, "/* test nested comment removed */"),
			expect:   "/* test nested comment removed */\n",
		},
	} {
		for _, sess := range testSession {
			t.Run(fmt.Sprintf("%s/%s", testSessionName(sess), test.name), func(t *testing.T) {
				buf := NewBuffer()
				err := test.comments.Build(sess.Dialect, buf)
				require.NoError(t, err)
				require.Equal(t, test.expect, buf.String())

				stmt := sess.Select("1")
				stmt.comments = test.comments

				buf2 := NewBuffer()
				err = stmt.Build(sess.Dialect, buf2)
				require.NoError(t, err)
				require.Equal(t, test.expect+"SELECT 1", buf2.String())

				one, err := stmt.ReturnInt64()
				require.NoError(t, err)
				require.EqualValues(t, 1, one)
			})
		}
	}
}

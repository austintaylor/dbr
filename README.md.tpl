# gocraft/dbr (database records)

[![GoDoc](https://godoc.org/github.com/gocraft/dbr?status.png)](https://godoc.org/github.com/gocraft/dbr)
[![FOSSA Status](https://app.fossa.com/api/projects/custom%2B4257%2Fgit%40github.com%3Agocraft%2Fdbr.git.svg?type=shield)](https://app.fossa.com/projects/custom%2B4257%2Fgit%40github.com%3Agocraft%2Fdbr.git?ref=badge_shield)
[![Go Report Card](https://goreportcard.com/badge/github.com/gocraft/dbr)](https://goreportcard.com/report/github.com/gocraft/dbr)
[![CircleCI](https://circleci.com/gh/gocraft/dbr.svg?style=svg)](https://circleci.com/gh/gocraft/dbr)

gocraft/dbr provides additions to Go's database/sql for super fast performance and convenience.

```
$ go get -u github.com/gocraft/dbr/v2
```

```go
import "github.com/gocraft/dbr/v2"
```

## Driver support

* MySQL
* PostgreSQL
* SQLite3
* MsSQL

## SQL trust boundaries

SQL syntax, identifiers, and data values are different inputs:

| Input | Treatment |
| --- | --- |
| Ordinary arguments for `?`, condition values, `Set` values, insert values | Data values, encoded/interpolated or bound by the execution path. Never concatenate request values into SQL. |
| `I("schema.table")`, `Eq`/comparison column names, `Set` keys, insert/update/delete table names, insert columns, returning columns, join table strings, `UseIndex`/`IgnoreIndex`/`ForceIndex` names | Quoted identifiers; dots separate qualified components, and embedded quote characters are escaped. |
| `Ident{"schema", "table.name"}` | Explicit identifier components; dots inside a component are literal. |
| String `Select` columns, string `From`, `GroupBy`, `OrderBy`, `OrderAsc`, `OrderDesc`, `OrderDir` | **Trusted raw SQL**, so expressions such as `COUNT(*)` continue to work. |
| `Expr`, `*BySql`, string `Where`/`Having`, join predicates, `Suffix`, string index/optimizer hints | **Trusted raw SQL templates**; use separate arguments for values where supported. |
| `As` aliases | One quoted identifier, including literal dots. |

Builders passed as arguments intentionally expand SQL structure, not data. Only
use application-owned builders and templates. Parameter binding or interpolation
does **not** make dynamic SQL structure safe. Quoting a name also does not authorize
access to that column/table: choose dynamic identifiers from an application
allow-list. Do not feed request strings directly to raw SQL APIs.

`I("table.column")` means a qualified name; `Ident{"table.column"}` means one
literal name containing a dot. Neither parses SQL expressions or prequoted names.
Use raw `"*"` / `"COUNT(*)"` for those expressions, not `I("*")`.
Quoting does not escape `?` placeholders. Wrap literal names, components and
aliases containing `?` with `EscapePlaceholders` before passing them to `I`,
`Ident`, `As` or string identifier arguments, e.g.
`Ident{"t", EscapePlaceholders(name)}.As(EscapePlaceholders(alias))`; explicit
`?`/`??` in templates keep their meaning.
Custom dialects can implement the optional `QuoteIdentPart(string) string` method
to support literal dots with `Ident` and `As` aliases; otherwise those components
return an error.
SQL Server continues to use double-quoted identifiers and requires
`QUOTED_IDENTIFIER ON`.

### Allow-listed dynamic columns and sorting

```go
columns := map[string]Ident{
	"name":    {"people", "display.name"},
	"created": {"people", "created_at"},
}
column, ok := columns[requestedColumn]
if !ok {
	return fmt.Errorf("unsupported column")
}
var direction string
switch requestedDirection {
case "asc":
	direction = "ASC"
case "desc":
	direction = "DESC"
default:
	return fmt.Errorf("unsupported direction")
}
query := sess.Select(column).From(I("people"))
query.Order = append(query.Order, Expr("? "+direction, column))
```

Here both the column and the direction come from fixed application choices.
The `Expr` template is trusted SQL; its identifier argument is explicitly quoted.
See the executable `ExampleIdent` for generated SQL.

## Examples

See [godoc](https://godoc.org/github.com/gocraft/dbr) for more examples.

### Open connections

{{ "ExampleOpen" | example }}

### Create and use Tx

{{ "ExampleTx" | example }}

### SelectStmt loads data into structs

{{ "ExampleSelectStmt_Load" | example }}

### SelectStmt with where-value interpolation

{{ "ExampleSelectStmt_Where" | example }}

### SelectStmt with joins

{{ "ExampleSelectStmt_Join" | example }}

### SelectStmt with raw SQL

{{ "ExampleSelectBySql" | example }}

### Question marks and placeholders

dbr uses an explicit, dialect-independent placeholder grammar, not a SQL lexer.
Each `?` consumes one value; `??` emits one literal question mark without
consuming a value. Runs are processed left-to-right (`???` is a literal `?`
followed by a placeholder). This applies everywhere, including single-quoted
strings, double-quoted/backtick/bracket identifiers, line/block comments,
MySQL `#` comments and PostgreSQL escape strings and dollar-quoted strings.
PostgreSQL JSON operators must be written `??`, `??|` and `??&`.
There is no automatic detection of operators or SQL quoting.

Existing `??` queries keep their meaning. For new literal fragments,
`EscapePlaceholders(fragment)` doubles question marks for one interpolation
pass; it does **not** quote SQL or sanitize untrusted SQL. Do not escape a whole
query containing intended placeholders, or re-escape manually escaped fragments.
Prefer argument values for data: encoded values are not scanned again.

```go
Expr("document ?? ? AND note = ?", "key", "why?")
Expr("note = 'why??' /* why?? */ AND id = ?", 7)
I(EscapePlaceholders("column?")).As(EscapePlaceholders("alias?"))
Select("*").Comment(EscapePlaceholders("why?"))
```

The same rules apply to fragments supplied to builders, including identifiers,
aliases, comments, raw column/table expressions and SQL values inlined during
`Build` (such as `Like` patterns). For example,
`Like("name", EscapePlaceholders("%why?%"))` escapes a literal pattern, whereas
`Eq("name", "why?")` already carries its data as an argument and needs no escaping.
Custom builders must escape literal fragments once before writing them into a
buffer, but must not escape their actual placeholder tokens.

Nested builders are expanded without rescanning their completed output; escapes
are therefore consumed once. Retained binary driver parameters share a single
dialect placeholder counter across nested builders; inline values and escaped
question marks do not advance it. The grammar is shared by direct interpolation
and execution's binary-binding path. A general prepared/parameterized execution
mode is not yet available; it must preserve this grammar when added.

Too many or too few arguments return `ErrPlaceholderCount`, without including
query text or values in that error. This contract does not validate SQL syntax,
server/session encoding settings or the safety of trusted raw SQL.

### InsertStmt adds data from struct

{{ "ExampleInsertStmt_Record" | example }}

### InsertStmt adds data from value

{{ "ExampleInsertStmt_Pair" | example }}


## Benchmark (2018-05-11)

```
BenchmarkLoadValues/sqlx_10-8         	    5000	    407318 ns/op	    3913 B/op	     164 allocs/op
BenchmarkLoadValues/dbr_10-8          	    5000	    372940 ns/op	    3874 B/op	     123 allocs/op
BenchmarkLoadValues/sqlx_100-8        	    2000	    584197 ns/op	   30195 B/op	    1428 allocs/op
BenchmarkLoadValues/dbr_100-8         	    3000	    558852 ns/op	   22965 B/op	     937 allocs/op
BenchmarkLoadValues/sqlx_1000-8       	    1000	   2319101 ns/op	  289339 B/op	   14031 allocs/op
BenchmarkLoadValues/dbr_1000-8        	    1000	   2310441 ns/op	  210092 B/op	    9040 allocs/op
BenchmarkLoadValues/sqlx_10000-8      	     100	  17004716 ns/op	 3193997 B/op	  140043 allocs/op
BenchmarkLoadValues/dbr_10000-8       	     100	  16150062 ns/op	 2394698 B/op	   90051 allocs/op
BenchmarkLoadValues/sqlx_100000-8     	      10	 170068209 ns/op	31679944 B/op	 1400053 allocs/op
BenchmarkLoadValues/dbr_100000-8      	      10	 147202536 ns/op	23680625 B/op	  900061 allocs/op
```

## Thanks & Authors
Inspiration from these excellent libraries:
* [sqlx](https://github.com/jmoiron/sqlx) - various useful tools and utils for interacting with database/sql.
* [Squirrel](https://github.com/lann/squirrel) - simple fluent query builder.

Authors:
* Jonathan Novak -- [https://github.com/cypriss](https://github.com/cypriss)
* Tai-Lin Chu -- [https://github.com/taylorchu](https://github.com/taylorchu)
* Sponsored by [UserVoice](https://eng.uservoice.com)

Contributors:
* Paul Bergeron -- [https://github.com/dinedal](https://github.com/dinedal) - SQLite dialect

## License
[![FOSSA Status](https://app.fossa.com/api/projects/custom%2B4257%2Fgit%40github.com%3Agocraft%2Fdbr.git.svg?type=large)](https://app.fossa.com/projects/custom%2B4257%2Fgit%40github.com%3Agocraft%2Fdbr.git?ref=badge_large)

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

## Query logging and tracing

Query receivers (including OpenTracing) receive placeholder SQL by default, even
though execution still uses client-side interpolation. Argument values and the
`args` field are omitted. Slices use one `?` marker for the whole collection;
binary arguments retain dialect placeholders. This diagnostic statement is not
intended for replay. `Like`/`NotLike` patterns and `ESCAPE` values use placeholders
in `Build` output and diagnostics; executed SQL remains interpolated.
LIKE patterns and ESCAPE strings retain the `??` to literal `?` convention,
decoded once by the normal left-to-right scanner. Lone/odd `?` runs now fail
locally with `ErrPlaceholderCount` instead of consuming unrelated builder values.
Use `EscapePlaceholders` when passing literal patterns or escape strings.

Query, scan, and transaction error events contain only an operation name and a
redaction notice; span errors contain a generic redaction notice. Neither retains
the original error or its classification. Driver errors
and scanner/valuer errors can repeat sensitive data. Callers still receive the
original errors, so applications must also avoid logging returned errors
indiscriminately. Default-mode receiver error return values are ignored.
`Rows`/`Iterate` errors after the query returns go directly to the caller, not
through query telemetry.

The existing receiver interfaces and event names are unchanged. To temporarily
restore legacy diagnostics during migration, explicitly implement
`UnsafeQueryDiagnosticReceiver` on your receiver:

```go
func (*DebugReceiver) UnsafeQueryDiagnostics() bool { return true }
```

This opts both logging and tracing into interpolated SQL, raw interpolation
arguments, original errors, and receiver error replacement. It can disclose
secrets; use only in controlled debugging environments, never ordinary telemetry.
The option is sampled once per query operation (including a Load's scan);
changes affect subsequent operations, not in-flight query diagnostics.

**Boundary:** this is value omission, not a SQL sanitizer. Literal SQL passed to
`*BySql`, `Expr`, raw conditions/suffixes, identifiers, comments, and SQL text
written by custom builders is retained verbatim and may contain secrets. Custom
builders must use placeholders plus `Buffer.WriteValue` for sensitive values,
not `EncodeString` or string concatenation. Builder-generated structural literals
(such as limits and boolean constants) remain visible. Direct driver calls,
`InterpolateForDialect`, and direct calls to tracing adapters are outside this
contract; their callers must control the content themselves.

## Examples

See [godoc](https://godoc.org/github.com/gocraft/dbr) for more examples.

### Open connections

```go
// create a connection (e.g. "postgres", "mysql", or "sqlite3")
conn, _ := Open("postgres", "...", nil)
conn.SetMaxOpenConns(10)

// create a session for each business unit of execution (e.g. a web request or goworkers job)
sess := conn.NewSession(nil)

// create a tx from sessions
sess.Begin()
```

### Create and use Tx

```go
sess := mysqlSession
tx, err := sess.Begin()
if err != nil {
	return
}
defer tx.RollbackUnlessCommitted()

// do stuff...

tx.Commit()
```

### SelectStmt loads data into structs

```go
// columns are mapped by tag then by field
type Suggestion struct {
	ID	int64		// id, will be autoloaded by last insert id
	Title	NullString	`db:"subject"`	// subjects are called titles now
	Url	string		`db:"-"`	// ignored
	secret	string		// ignored
}

// By default gocraft/dbr converts CamelCase property names to snake_case column_names.
// You can override this with struct tags, just like with JSON tags.
// This is especially helpful while migrating from legacy systems.
var suggestions []Suggestion
sess := mysqlSession
sess.Select("*").From("suggestions").Load(&suggestions)
```

### SelectStmt with where-value interpolation

```go
// database/sql uses prepared statements, which means each argument
// in an IN clause needs its own question mark.
// gocraft/dbr, on the other hand, handles interpolation itself
// so that you can easily use a single question mark paired with a
// dynamically sized slice.

sess := mysqlSession
ids := []int64{1, 2, 3, 4, 5}
sess.Select("*").From("suggestions").Where("id IN ?", ids)
```

### SelectStmt with joins

```go
sess := mysqlSession
sess.Select("*").From("suggestions").
	Join("subdomains", "suggestions.subdomain_id = subdomains.id")

sess.Select("*").From("suggestions").
	LeftJoin("subdomains", "suggestions.subdomain_id = subdomains.id")

// join multiple tables
sess.Select("*").From("suggestions").
	Join("subdomains", "suggestions.subdomain_id = subdomains.id").
	Join("accounts", "subdomains.accounts_id = accounts.id")
```

### SelectStmt with raw SQL

```go
SelectBySql("SELECT `title`, `body` FROM `suggestions` ORDER BY `id` ASC LIMIT 10")
```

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

```go
type Suggestion struct {
	ID		int64
	Title		NullString
	CreatedAt	time.Time
}
sugg := &Suggestion{
	Title:		NewNullString("Gopher"),
	CreatedAt:	time.Now(),
}
sess := mysqlSession
sess.InsertInto("suggestions").
	Columns("title").
	Record(sugg).
	Exec()

// id is set automatically
fmt.Println(sugg.ID)
```

### InsertStmt adds data from value

```go
sess := mysqlSession
sess.InsertInto("suggestions").
	Pair("title", "Gopher").
	Pair("body", "I love go.")
```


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

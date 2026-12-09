package dialect

import "strings"

var (
	// MySQL dialect
	MySQL = mysql{}
	// PostgreSQL dialect
	PostgreSQL = postgreSQL{}
	// SQLite3 dialect
	SQLite3 = sqlite3{}
	// MSSQL dialect
	MSSQL = mssql{}
)

const (
	timeFormat = "2006-01-02 15:04:05.000000"
)

func quoteIdent(s, quote string) string {
	parts := strings.Split(s, ".")
	for i, part := range parts {
		parts[i] = quoteIdentPart(part, quote)
	}
	return strings.Join(parts, ".")
}

func quoteIdentPart(s, quote string) string {
	return quote + strings.ReplaceAll(s, quote, quote+quote) + quote
}

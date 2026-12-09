package dbr

type raw struct {
	Query string
	Value []interface{}
}

// Expr allows raw expression to be used when current SQL syntax is
// not supported by gocraft/dbr.
// query must be trusted SQL. Ordinary values belong in value, not query;
// Builder arguments such as I and Ident intentionally expand as SQL structure.
func Expr(query string, value ...interface{}) Builder {
	return &raw{Query: query, Value: value}
}

func (raw *raw) Build(_ Dialect, buf Buffer) error {
	buf.WriteString(raw.Query)
	buf.WriteValue(raw.Value...)
	return nil
}

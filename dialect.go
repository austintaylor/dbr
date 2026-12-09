package dbr

import "time"

// Dialect abstracts database driver differences in encoding
// types, and placeholders.
//
// Custom dialects may additionally implement QuoteIdentPart(string) string to
// quote one literal identifier component, including any dots. Ident uses this
// optional method; without it, components containing dots return an error.
type Dialect interface {
	// QuoteIdent quotes a qualified identifier, treating dots as separators.
	QuoteIdent(id string) string

	EncodeString(s string) string
	EncodeBool(b bool) string
	EncodeTime(t time.Time) string
	EncodeBytes(b []byte) string

	Placeholder(n int) string
}

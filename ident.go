package dbr

import (
	"fmt"
	"strings"
)

// I is a quoted identifier. Dots separate qualified name components.
// Use Ident for components that contain literal dots.
type I string

// Build quotes string with dialect.
func (i I) Build(d Dialect, buf Buffer) error {
	buf.WriteString(d.QuoteIdent(string(i)))
	return nil
}

// As creates an alias for expr.
func (i I) As(alias string) Builder {
	return as(i, alias)
}

// Ident is an identifier with explicit components. Unlike I, dots inside each
// component are literal: Ident{"schema", "table.name"} names one table in schema.
// Identifiers are quoted, not checked against application access rules.
type Ident []string

// Build quotes each identifier component with the dialect.
func (i Ident) Build(d Dialect, buf Buffer) error {
	if len(i) == 0 {
		return fmt.Errorf("dbr: identifier requires at least one component")
	}
	for n, part := range i {
		if n > 0 {
			buf.WriteString(".")
		}
		if quoter, ok := d.(interface{ QuoteIdentPart(string) string }); ok {
			buf.WriteString(quoter.QuoteIdentPart(part))
		} else {
			if strings.Contains(part, ".") {
				return fmt.Errorf("dbr: dialect %T does not support literal dots in identifiers", d)
			}
			buf.WriteString(d.QuoteIdent(part))
		}
	}
	return nil
}

// As creates an alias for the identifier.
func (i Ident) As(alias string) Builder {
	return as(i, alias)
}

func as(expr interface{}, alias string) Builder {
	return BuildFunc(func(d Dialect, buf Buffer) error {
		buf.WriteString(placeholder)
		buf.WriteValue(expr)
		buf.WriteString(" AS ")
		return (Ident{alias}).Build(d, buf)
	})
}

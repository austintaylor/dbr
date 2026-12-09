package dbr

import "strings"

const (
	openingSQLComment = "/*"
	closingSQLComment = "*/"
	space             = " "
	newline           = "\n"
)

// Comments represents a set of SQL comments. Delimiters are removed when comments
// are appended or built, including delimiters exposed by removing other pairs.
type Comments []string

// Append adds a comment, removing SQL comment delimiters and surrounding whitespace.
func (comments Comments) Append(comment string) Comments {
	comments = append(comments, sanitizeComment(comment))
	return comments
}

func sanitizeComment(comment string) string {
	text := make([]byte, 0, len(comment))
	for i := 0; i < len(comment); i++ {
		c := comment[i]
		if n := len(text); n > 0 &&
			(text[n-1] == '/' && c == '*' || text[n-1] == '*' && c == '/') {
			text = text[:n-1]
		} else {
			text = append(text, c)
		}
	}
	return strings.TrimSpace(string(text))
}

// Build writes each comment in the form of "/* some comment */\n".
func (comments Comments) Build(d Dialect, buf Buffer) error {
	for _, comment := range comments {
		comment = sanitizeComment(comment)
		words := []string{openingSQLComment, space, comment, space, closingSQLComment, newline}
		for _, str := range words {
			if _, err := buf.WriteString(str); err != nil {
				return err
			}
		}
	}
	return nil
}

// Package present contains formatting shared by read-only tools and drafts.
package present

import (
	"strings"
	"unicode"
)

// Text renders exchange-supplied text in a single Markdown line or table cell.
// Keep the original values in structured results. Only the application builds
// links and headings, and the MCP instructions treat all market text as data.
func Text(value string) string {
	var out strings.Builder
	space := false
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
			space = out.Len() > 0
			continue
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		switch r {
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '&':
			out.WriteString("&amp;")
		case '\\', '`', '*', '_', '[', ']', '|', '~', '#', '$':
			out.WriteByte('\\')
			out.WriteRune(r)
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

package session

import (
	"strconv"
	"strings"
	"unicode"
)

// Printable makes text from outside Mutascope safe to show. Characters that
// are not printable are replaced by their Go escapes: newlines and tabs,
// terminal escape sequences, and the invisible characters that change the
// direction of text.
//
// Names, paths and error messages can contain anything. Unescaped, they could
// redraw a terminal, fake a table row, or show a file name back to front.
func Printable(text string) string {
	if !strings.ContainsFunc(text, isUnprintable) {
		return text
	}
	var safe strings.Builder
	for _, character := range text {
		if isUnprintable(character) {
			quoted := strconv.QuoteRuneToASCII(character)
			safe.WriteString(quoted[1 : len(quoted)-1])
		} else {
			safe.WriteRune(character)
		}
	}
	return safe.String()
}

func isUnprintable(character rune) bool {
	return !unicode.IsPrint(character)
}

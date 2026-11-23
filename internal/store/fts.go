package store

import (
	"strings"
	"unicode"
)

// stopwords are ignored when looking for similar posts so "the"/"for" don't match everything.
var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true, "be": true,
	"but": true, "by": true, "can": true, "for": true, "from": true, "have": true, "i": true,
	"in": true, "is": true, "it": true, "of": true, "on": true, "or": true, "please": true,
	"should": true, "so": true, "that": true, "the": true, "this": true, "to": true,
	"we": true, "with": true, "would": true, "you": true, "add": true, "like": true,
}

// FTSQuery turns free user text into a safe FTS5 MATCH expression.
// Every word becomes a quoted prefix term ("word"*), so FTS5 operators typed by
// users have no effect. anyWord joins with OR (similar posts) instead of AND (search).
// Returns "" when there's nothing searchable.
func FTSQuery(text string, anyWord bool) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	terms := make([]string, 0, len(words))
	seen := map[string]bool{}
	for _, w := range words {
		if seen[w] || (anyWord && (len([]rune(w)) < 3 || stopwords[w])) {
			continue
		}
		seen[w] = true
		terms = append(terms, `"`+w+`"*`)
		if len(terms) == 12 {
			break
		}
	}
	sep := " "
	if anyWord {
		sep = " OR "
	}
	return strings.Join(terms, sep)
}

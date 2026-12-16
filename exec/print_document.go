package exec

import (
	"encoding/json"
	"strings"
)

// PrintDocument parses an executable document using the executor's syntax
// options and prints compact GraphQL. It preserves source order and number
// spelling, removes comments and normalizes string literals.
func (e *Executor) PrintDocument(query string) (string, error) {
	source := normalizeSource(query)
	tokens, err := e.sharedLexNormalized(source)
	if err != nil {
		return "", err
	}
	if _, err := parseExecutableTokens(e, source, tokens, nil, e.maxSelectionDepth); err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(len(source))
	prev := tokenEOF
	for _, tok := range tokens {
		if tok.kind == tokenEOF {
			break
		}
		if prev != tokenEOF && prev != tokenDollar && prev != tokenAt && prev != tokenSpread && prev != tokenParenOpen && prev != tokenBracketOpen && tok.kind != tokenParenOpen && tok.kind != tokenParenClose && tok.kind != tokenBracketClose && tok.kind != tokenBang && tok.kind != tokenColon {
			b.WriteByte(' ')
		}
		if tok.kind == tokenString {
			encoded, err := json.Marshal(tok.value)
			if err != nil {
				return "", err
			}
			b.Write(encoded)
		} else {
			b.WriteString(tok.value)
		}
		prev = tok.kind
	}
	return b.String(), nil
}

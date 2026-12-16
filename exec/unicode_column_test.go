package exec

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/grx-gql/grx/core"
)

func TestUnicodeSourceColumns(t *testing.T) {
	for _, prefix := range []string{
		"{echo(text:\"café\") ",
		"{echo(text:\"树🌍\") ",
		"{echo(text:\"\\u00E9🌍\") ",
		"{echo(text:\"a\\\"é\") ",
		"{echo(text:\"\"\"é\r\n    火🌍\"\"\") ",
		"{echo(text:\"🍋\")\r\n  ",
	} {
		line := normalizeSource(prefix)
		want := core.Location{Line: strings.Count(line, "\n") + 1, Column: utf8.RuneCountInString(line[strings.LastIndexByte(line, '\n')+1:]) + 1}
		doc, err := parseDocument(prefix+"other}", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := doc.Selections[1].Location; got != want {
			t.Errorf("selection after %q: got %v want %v", prefix, got, want)
		}
		_, err = parseDocument(prefix+"?}", nil)
		pe, ok := err.(parseError)
		if !ok || len(pe.locations) != 1 || pe.locations[0] != want {
			t.Errorf("parse error after %q: got %#v want %v", prefix, err, want)
		}
	}
}

func TestSourceWidthAcrossByteBoundaries(t *testing.T) {
	for n := 0; n < 33; n++ {
		for _, text := range []string{"", "é", "雪", "🌍", "e\u0301", "🚀é🧩树", "👩‍💻", "�"} {
			raw := strings.Repeat("x", n) + strings.Repeat(text, 7)
			if got, want := sourceWidth(raw), utf8.RuneCountInString(raw); got != want {
				t.Fatalf("sourceWidth(%q)=%d want %d", raw, got, want)
			}
		}
	}
}

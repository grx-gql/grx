package exec

import (
	"strings"
	"testing"
)

func TestEscapedStringBoundaries(t *testing.T) {
	const tail = " suffix"
	for _, tc := range []struct{ literal, want string }{
		{"\"x\\\"y\"", "x\"y"},
		{"\"x\\\\\"", "x\\"},
		{"\"a\\\\\\\"b\"", "a\\\"b"},
		{"\"\\uD83D\\uDE00\\n雪\"", "😀\n雪"},
		{"\"\\u{1F600}\\t\\u0000\"", "😀\t\x00"},
		{"\"\\n" + strings.Repeat("a", 1500) + "\"", "\n" + strings.Repeat("a", 1500)},
	} {
		s := "prefix " + tc.literal + tail + strings.Repeat("\"xx\"", 64)
		got, next, err := readString(s, len("prefix "))
		if err != nil || got != tc.want || next != len("prefix ")+len(tc.literal) {
			t.Errorf("got %q at %d with %v, want %q", got, next, err, tc.want)
		}
	}
	for _, s := range []string{"\"\\n", "\"\\\"", "\"\\u{9999999}\"", "\"\\n\xff\"", "\"\\tbad\r\"", "\"\\n\\"} {
		if _, _, err := readString(s, 0); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestEscapedStringSizeExcludesLaterTokens(t *testing.T) {
	tail := strings.Repeat(` "later"`, 256)
	for _, body := range []string{`a\n`, `a\\`, `a\"b`, `a\\\"b`, `quote\"end\\`, `\u{1f600}`} {
		input := body + `"` + tail
		if got := escapedStringSize(input, strings.IndexByte(body, '\\')); got != len(body) {
			t.Errorf("size of %q = %d, want %d", body, got, len(body))
		}
	}
}

func BenchmarkEscapedStringList(b *testing.B) {
	source := strings.Repeat(`"Lusaka\nZambia"`, 128)
	b.ReportAllocs()
	for b.Loop() {
		for pos := 0; pos < len(source); {
			_, next, err := readString(source, pos)
			if err != nil {
				b.Fatal(err)
			}
			pos = next
		}
	}
}

func TestDenseEscapesWithLongSuffix(t *testing.T) {
	body := strings.Repeat(`\"`, 2048) + `\n\u0061\\\/`
	doc := `"` + body + `"` + strings.Repeat(" ", 1<<20)
	got, end, err := readString(doc, 0)
	if err != nil || end != len(body)+2 || got != strings.Repeat(`"`, 2048)+"\na\\/" {
		t.Fatalf("decoded %d bytes at %d, error %v", len(got), end, err)
	}
	if size := escapedStringSize(doc[1:], 0); size > len(body) {
		t.Fatalf("reserved %d bytes", size)
	}
}

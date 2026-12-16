package exec

import "testing"

func TestBlockStringIndentOnBlankLines(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"\n    A\n  \n    B\n", "A\n\nB"},
		{"\n    A\n\t\n    B\n", "A\n\nB"},
		{"  A\n    B\n     \n    C", "  A\nB\n \nC"},
		{"\r\n\t\t树\r\t\r\n\t\t🌍\n", "树\n\n🌍"},
		{" \t  ", ""},
		{"   A  ", "   A  "},
		{"A\nB\n  \nC", "A\nB\n  \nC"},
	} {
		s := `"""` + tc.body + `"""`
		got, end, err := readBlockString(s, 0)
		if err != nil || end != len(s) || got != tc.want {
			t.Errorf("%q: got %q,%d,%v want %q", tc.body, got, end, err, tc.want)
		}
	}
}

func TestBlockStringDelimiterAndEncoding(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`"""a \""" b \""" c""" tail`, `a """ b """ c`},
		{`"""\"""""" tail`, `"""`},
		{`"""é "" 🌍""" tail`, `é "" 🌍`},
		{`"""""" tail`, ""},
	} {
		got, end, err := readBlockString("a"+tc.source, 1)
		if err != nil || got != tc.want || end != len(tc.source)+1-len(" tail") {
			t.Errorf("%q: got %q at %d (%v)", tc.source, got, end, err)
		}
	}
	for _, s := range []string{`"""no end`, `"""a \"""`, `"""\"""` + "\xff" + `"""`} {
		if _, _, err := readBlockString(s, 0); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

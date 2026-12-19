package session

import "testing"

func TestPrintable(t *testing.T) {
	cases := []struct {
		name, text, want string
	}{
		{"plain", "/work/web", "/work/web"},
		{"international text is kept", "/work/東京/café", "/work/東京/café"},
		{"newline and tab", "a\tb\nc", `a\tb\nc`},
		{"terminal escape sequence", "\x1b[2Jweb", `\x1b[2Jweb`},
		{"carriage return", "failed\rok", `failed\rok`},
		// U+202E reverses the text after it: "cod.exe" would read "exe.doc".
		{"right-to-left override", "/root/\u202ecod.exe", `/root/\u202ecod.exe`},
		{"directional isolates", "\u2066a\u2069", `\u2066a\u2069`},
		{"zero-width space", "a\u200bb", `a\u200bb`},
		{"empty", "", ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := Printable(testCase.text); got != testCase.want {
				t.Errorf("Printable(%q) = %q, want %q", testCase.text, got, testCase.want)
			}
		})
	}
}

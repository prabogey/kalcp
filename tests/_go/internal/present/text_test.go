package present

import "testing"

func TestText(t *testing.T) {
	for raw, want := range map[string]string{
		" A\n # Title\t\u202e| **B** ": "A \\# Title \\| \\*\\*B\\*\\*",
		"<img> & [x](url)":             "&lt;img&gt; &amp; \\[x\\](url)",
		"\\`quote`":                    "\\\\\\`quote\\`",
		"Résumé — 17¢":                 "Résumé — 17¢",
	} {
		if got := Text(raw); got != want {
			t.Errorf("Text(%q) = %q, want %q", raw, got, want)
		}
	}
}

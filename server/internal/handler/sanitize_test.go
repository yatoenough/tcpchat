package handler

import "testing"

func TestSanitize(t *testing.T) {
	tests := map[string]string{
		"plain text":           "plain text",
		"tab\there":            "tab here",
		"clear\x1b[2Jscreen":   "clear[2Jscreen",
		"bell\a":               "bell",
		"cr\rlf":               "crlf",
		"rtl \u202Egnp.exe":    "rtl gnp.exe",
		"bad utf8 \xff":        "bad utf8 �",
		"unicode ok: привет ✓": "unicode ok: привет ✓",
	}

	for in, want := range tests {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

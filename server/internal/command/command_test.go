package command

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		input string
		want  Result
	}{
		{"hello", Result{}},
		{"hello :help", Result{}},
		{":help", Result{Handled: true, Response: HelpText}},
		{":HELP", Result{Handled: true, Response: HelpText}},
		{":help extra args", Result{Handled: true, Response: HelpText}},
		{":quit", Result{Handled: true, Quit: true, Response: "Goodbye.\n"}},
		{":", Result{Handled: true, Response: "Unknown command. Type :help for available commands.\n"}},
		{":nope", Result{Handled: true, Response: "Unknown command. Type :help for available commands.\n"}},
	}

	for _, tt := range tests {
		if got := Parse(tt.input); got != tt.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.input, got, tt.want)
		}
	}
}

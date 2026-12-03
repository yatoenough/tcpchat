package command

import "strings"

const HelpText = "Commands:\n" +
	"  :help          Show this help message.\n" +
	"  :quit          Disconnect from the chat.\n" +
	"  :pubkey <key>  Publish your end-to-end encryption key (the client does this).\n"

type Result struct {
	Handled  bool
	Quit     bool
	Response string
}

func Parse(input string) Result {
	if !strings.HasPrefix(input, ":") {
		return Result{}
	}

	fields := strings.Fields(strings.TrimPrefix(input, ":"))
	if len(fields) == 0 {
		return Result{Handled: true, Response: "Unknown command. Type :help for available commands.\n"}
	}

	name := strings.ToLower(fields[0])
	switch name {
	case "help":
		return Result{Handled: true, Response: HelpText}
	case "quit":
		return Result{Handled: true, Quit: true, Response: "Goodbye.\n"}
	default:
		return Result{Handled: true, Response: "Unknown command. Type :help for available commands.\n"}
	}
}

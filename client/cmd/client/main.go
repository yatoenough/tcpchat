package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/yatoenough/tcpchat/client/internal/keystore"
	"github.com/yatoenough/tcpchat/client/internal/ui"
)

func main() {
	addr := flag.String("addr", "localhost:6767", "server address")
	user := flag.String("user", "", "username to fill in")
	keysPath := flag.String("keys", "", "key file (default: tcpchat/keys.json in the user config directory)")
	flag.Parse()

	opts := ui.Options{Addr: *addr, Username: *user}
	opts.Keys, opts.KeysErr = openKeys(*keysPath)

	if _, err := tea.NewProgram(ui.New(opts)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "tcpchat:", err)
		os.Exit(1)
	}
}

func openKeys(path string) (*keystore.Store, error) {
	if path == "" {
		p, err := keystore.DefaultPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	return keystore.Open(path)
}

// histolog saves Ghostty scrollback before it's cleared, and lets you
// browse and search what was saved.
//
// Usage:
//
//	histolog [-dir DIR] [TEXT...]      browse dumps, optionally searching for TEXT
//	histolog save [-tag TAG] FILE      save a dump (called by the zsh widgets)
//	histolog init zsh                  print the zsh integration
//	histolog init ghostty              print the Ghostty keybinds
//
// Settings come from ~/.config/histolog/config. See config.go.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "save":
			exit(runSave(args[1:]))
		case "init":
			exit(runInit(args[1:]))
		case "help", "-h", "--help":
			fmt.Print(usage)
			return
		}
	}
	exit(runBrowse(args))
}

const usage = `histolog saves Ghostty scrollback before it's cleared, and lets you
browse and search what was saved.

Usage:
  histolog [-dir DIR] [TEXT...]   browse dumps, optionally searching for TEXT
  histolog save [-tag TAG] FILE   save a dump (called by the zsh widgets)
  histolog init zsh               print the zsh integration
  histolog init ghostty           print the Ghostty keybinds

To search for a word that is also a command, put -- first:
  histolog -- init

Settings: ~/.config/histolog/config
`

// exit ends the program: status 0 for a nil error, 1 otherwise.
func exit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "histolog:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runBrowse(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("histolog", flag.ContinueOnError)
	dir := fs.String("dir", cfg.Dir, "folder of saved dumps")
	fs.Usage = func() { fmt.Fprint(fs.Output(), usage) }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	query := strings.Join(fs.Args(), " ")

	p := tea.NewProgram(newModel(*dir, query), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = p.Run()
	return err
}

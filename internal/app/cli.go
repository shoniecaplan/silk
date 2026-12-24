package app

import (
	"fmt"
	"io"
)

const usage = `Silk — terminal dashboard and SSH launcher for Tailscale

Usage
  silk             Open the dashboard
  silk --help      Show this help
  silk --version   Print the version

Select a machine with ↑/↓. Enter opens a shell, h opens htop, and ? shows help.
Press Ctrl+] to return to Silk by default. Press q to quit.

Requires the Tailscale CLI and OpenSSH for remote machines, and tmux for sessions.
Optional configuration lives in ~/.config/silk/config.toml.
`

// Run handles command-line flags or opens the dashboard.
func Run(args []string, out io.Writer, version string) error {
	if len(args) == 0 {
		return run()
	}
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			_, err := io.WriteString(out, usage)
			return err
		case "-v", "--version":
			_, err := fmt.Fprintln(out, "silk", version)
			return err
		}
	}
	return fmt.Errorf("unexpected argument %q (try silk --help)", args[0])
}

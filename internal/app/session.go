package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type action int

const (
	sampleMetrics action = iota
	openShell
	openHtop
)

var controlKey = regexp.MustCompile(`^Ctrl\+([a-zA-Z]|\])$`)

func sessionConfig(origin string, p peer, key string) (string, error) {
	if !controlKey.MatchString(key) {
		return "", fmt.Errorf("return_key must be Ctrl+] or Ctrl plus a letter")
	}
	char := strings.ToLower(key[len(key)-1:])
	destination := unsafeName.ReplaceAllString(p.name, "_")
	origin = unsafeName.ReplaceAllString(origin, "_")
	identity := origin + " → " + destination
	if p.local {
		identity = "◆ " + destination
	} else if color {
		identity = "#[fg=colour245]" + origin + " #[fg=colour110]→ #[default]" + destination
	}
	style := "bg=colour236,fg=colour252"
	if !color {
		style = "reverse"
	}
	// Only the private server reads this file. Leave prefixes to the user's
	// outer tmux and remote tmux, and reserve one key in the root table.
	// Only suppress screen switches on the outer terminal. Programs in the
	// pane can still use their own alternate screen normally.
	// Accept OSC 52 from programs in the pane, including remote tmux copy mode.
	return fmt.Sprintf(`set -as terminal-overrides ',*:smcup@:rmcup@'
set -as terminal-features ',screen*:clipboard,tmux*:clipboard'
set -s set-clipboard on
set -g prefix None
set -g prefix2 None
set -s escape-time 10
set -g status-interval 0
set -g status-style '%s'
set -g status-format[0] ' %s#[align=right]^%s return '
unbind-key -a -T root
bind-key -n 'C-%s' kill-session
bind-key -n 0x%02x kill-session
`, style, identity, strings.ToUpper(char), char, char[0]&31), nil
}

// Keep errors visible until the user acknowledges them, including SSH
// authentication failures. The command and arguments stay separate.
const runInPane = `"$@" || {
 printf '\nSession ended. Press Enter to return.'
 IFS= read -r reply
}`

func privateTmux(ctx context.Context, socket string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "tmux", append([]string{"-u", "-S", socket}, args...)...)
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "TMUX=") && !strings.HasPrefix(v, "TMUX_PANE=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd
}

func runSession(ctx context.Context, dir, origin string, p peer, key string, program []string) error {
	conf, err := sessionConfig(origin, p, key)
	if err != nil {
		return err
	}
	dir, err = os.MkdirTemp(dir, "view-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "tmux.conf")
	if err := os.WriteFile(file, []byte(conf), 0600); err != nil {
		return err
	}
	socket := filepath.Join(dir, "tmux")
	args := []string{"-f", file, "new-session", "-s", "silk", "--", "/bin/sh", "-c", runInPane, "silk"}
	cmd := privateTmux(ctx, socket, append(args, program...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	var diag diagnostic
	cmd.Stderr = &diag
	err = cmd.Run()
	// A detached or interrupted client must not leave an orphan session.
	if _, e := os.Stat(socket); e == nil {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		privateTmux(cleanup, socket, "kill-server").Run()
	}
	if err != nil {
		return fmt.Errorf("tmux: %s", diag.message(err.Error()))
	}
	return nil
}

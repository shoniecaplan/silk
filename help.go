package main

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type helpView struct {
	lines  []string
	offset int
}

var shellUser = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

// Resolve the same account as SSH without connecting or installing a key.
func loginHint(ctx context.Context, p peer) string {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	p = p.target(ctx)
	host := p.ip
	if p.dnsLabel != "" {
		host = p.dnsLabel
	}
	if p.user == "" {
		data, _ := exec.CommandContext(ctx, "ssh", "-G", "-o", "HostName="+p.ip, host).Output()
		for _, line := range strings.Split(string(data), "\n") {
			if user, ok := strings.CutPrefix(line, "user "); ok {
				p.user = user
				break
			}
		}
	}
	if !shellUser.MatchString(p.user) {
		return "Check your SSH username in the README."
	}
	return "ssh-copy-id " + p.user + "@" + host
}

func openHelp(ctx context.Context, r *row, key string) *helpView {
	var lines []string
	if r != nil && !r.local {
		lines = []string{
			"Automatic login · " + r.name,
			"Choose one method.",
			"Option A · SSH key",
			"  Run locally to install your public key",
			"  " + loginHint(ctx, r.peer),
			"",
			"Option B · Tailscale SSH",
			"  Enable it on the remote machine.",
			"  Allow access in your tailnet policy.",
			"",
		}
	}
	lines = append(lines, "Shortcuts")
	for _, item := range [][2]string{
		{"↑ ↓", "Select a machine"},
		{"Enter", "Open a shell"},
		{"h", "Open htop"},
		{key, "Return to Silk"},
		{"c m n", "Sort by CPU, RAM, or name"},
		{"r", "Refresh machines"},
		{"q", "Quit Silk"},
	} {
		lines = append(lines, fmt.Sprintf("  %-8s%s", item[0], item[1]))
	}
	return &helpView{lines: lines}
}

func (v *helpView) frame(w, h int) string {
	var lines []string
	for _, line := range v.lines {
		// Keep the command together when only the indentation would wrap.
		if strings.HasPrefix(line, "  ssh-copy-id ") && len(line) > w {
			line = strings.TrimSpace(line)
		}
		chars := []rune(line)
		for len(chars) > w {
			lines = append(lines, string(chars[:w]))
			chars = chars[w:]
		}
		text := string(chars)
		if line == "Choose one method." && h > 6 {
			lines = append(lines, text, "")
			continue
		}
		if strings.HasPrefix(line, "Option ") || line == "Shortcuts" {
			text = paint(90, text)
		}
		lines = append(lines, text)
	}
	footer := "esc back"
	limit := h - 1
	if len(lines) > limit {
		footer = "↑↓ scroll    esc back"
	}
	v.offset = min(max(0, v.offset), max(0, len(lines)-limit))
	body := lines[v.offset:min(len(lines), v.offset+limit)]
	return fmt.Sprintf("\033[H\033[J%s\033[%d;1H%s", strings.Join(body, "\r\n"), h, paint(90, footer))
}

func (v *helpView) handle(key string) *helpView {
	switch key {
	case "?", "\033", "q":
		return nil
	case "j", "\033[B":
		v.offset++
	case "k", "\033[A":
		v.offset--
	}
	return v
}

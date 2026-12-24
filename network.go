package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

type config struct {
	ReturnKey string `toml:"return_key"`
	Refresh   int
	User      string
	Exclude   []string
	Hosts     map[string]struct{ User string }
}

func settings() (config, error) {
	c := config{Refresh: 3, ReturnKey: "Ctrl+]"}
	home, err := os.UserHomeDir()
	if err != nil {
		return c, err
	}
	meta, err := toml.DecodeFile(filepath.Join(home, ".config", "silk", "config.toml"), &c)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if len(meta.Undecoded()) > 0 {
		return c, fmt.Errorf("unknown config key %s", meta.Undecoded()[0])
	}
	if !controlKey.MatchString(c.ReturnKey) {
		return c, errors.New("return_key must be Ctrl+] or Ctrl plus a letter")
	}
	if c.Refresh < 1 || c.Refresh > 3600 {
		return c, errors.New("refresh must be 1–3600 seconds")
	}
	return c, nil
}

type peer struct {
	name, ip, user     string
	mac, online        bool
	dnsLabel, keyAlias string
	local              bool
}
type inventory struct {
	peers map[string]peer
	err   error
}

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9._-]`)

func discover(ctx context.Context, c config) inventory {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if _, err := exec.LookPath("tailscale"); err != nil {
		return inventory{err: errors.New("Install the Tailscale CLI and sign in")}
	}
	for _, tool := range []string{"ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			return inventory{err: fmt.Errorf("Install OpenSSH (missing %s)", tool)}
		}
	}
	data, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
	if err != nil {
		return inventory{err: fmt.Errorf("tailscale status failed (%v) — check Tailscale", err)}
	}
	return decode(data, c)
}

func decode(data []byte, c config) inventory {
	var status struct {
		BackendState string
		Peer         map[string]struct {
			HostName, DNSName, OS string
			Online                bool
			TailscaleIPs          []string
		}
	}
	if err := json.Unmarshal(data, &status); err != nil {
		return inventory{err: err}
	}
	if status.BackendState != "Running" {
		return inventory{err: errors.New("Tailscale is not running")}
	}
	result := inventory{peers: map[string]peer{}}
next:
	for id, p := range status.Peer {
		osName := strings.ToLower(p.OS)
		if osName != "linux" && osName != "macos" && osName != "darwin" {
			continue
		}
		name, _, _ := strings.Cut(p.DNSName, ".")
		label := ""
		if validLabel.MatchString(name) {
			label = name
		}
		if name == "" {
			name = p.HostName
		}
		name = unsafeName.ReplaceAllString(name, "_")
		for _, x := range c.Exclude {
			if x == name || x == p.HostName {
				continue next
			}
		}
		user := c.User
		if u := c.Hosts[name].User; u != "" {
			user = u
		}
		for _, addr := range p.TailscaleIPs {
			if net.ParseIP(addr) != nil {
				result.peers[id] = peer{name: name, ip: addr, user: user, mac: osName != "linux", online: p.Online, dnsLabel: label}
				break
			}
		}
	}
	return result
}

var validLabel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,62}$`)

// Resolve OpenSSH's Host rules against the short name, but always connect
// to the tailnet address. Leave authentication to the SSH client.
func (p peer) sshConfig(ctx context.Context) string {
	args := []string{"-G", "-o", "HostName=" + p.ip}
	if p.user != "" {
		args = append(args, "-l", p.user)
	}
	dest := p.dnsLabel
	if dest == "" {
		dest = p.ip
	}
	data, err := exec.CommandContext(ctx, "ssh", append(args, dest)...).Output()
	if err != nil {
		return ""
	}
	return string(data)
}

// HostKeyAlias is a literal lookup name. OpenSSH adds [host]:port itself
// only when no alias is supplied.
func (p peer) target(ctx context.Context) peer {
	if p.dnsLabel == "" {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	config := p.sshConfig(ctx)
	if config == "" {
		return p
	}
	port := "22"
	var files []string
	for _, line := range strings.Split(config, "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "hostkeyalias":
			return p // honour the user's explicit alias
		case "port":
			port = value
		case "userknownhostsfile", "globalknownhostsfile":
			files = append(files, strings.Fields(value)...)
		}
	}
	address, alias := p.ip, p.dnsLabel
	if port != "22" {
		address = "[" + address + "]:" + port
		alias = "[" + alias + "]:" + port
	}
	for _, file := range files {
		if file == "none" {
			continue
		}
		if _, err := os.Stat(file); os.IsNotExist(err) {
			continue
		}
		// Keep existing IP pins (including hashed entries) authoritative.
		if exec.CommandContext(ctx, "ssh-keygen", "-F", address, "-f", file).Run() == nil {
			return p
		}
	}
	if ctx.Err() == nil {
		p.keyAlias = alias
	}
	return p
}

func (p peer) command(ctx context.Context, mode action, interval int, socket string) *exec.Cmd {
	script := linuxScript
	if p.mac {
		script = macScript
	}
	if p.local {
		if mode == openShell {
			shell := os.Getenv("SHELL")
			if shell == "" {
				shell = "/bin/sh"
			}
			return exec.CommandContext(ctx, shell, "-i")
		}
		if mode == openHtop {
			return exec.CommandContext(ctx, "htop")
		}
		cmd := exec.CommandContext(ctx, "/bin/sh", "-s", "--", fmt.Sprint(interval))
		cmd.Stdin = strings.NewReader(script)
		// Stop the sampler pipeline (including iostat or sleep) as a group.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		return cmd
	}
	args := []string{"-o", "ConnectTimeout=6", "-o", "ClearAllForwardings=yes"}
	if socket != "" {
		args = append(args, "-S", socket)
	}
	dest := p.ip
	if p.dnsLabel != "" {
		dest = p.dnsLabel
		args = append(args, "-o", "HostName="+p.ip)
		if p.keyAlias != "" {
			args = append(args, "-o", "HostKeyAlias="+p.keyAlias)
		}
	}
	if p.user != "" {
		args = append(args, "-l", p.user)
	}
	if mode != sampleMetrics {
		args = append(args, "-t", "-o", "BatchMode=no", "-o", "StrictHostKeyChecking=ask", "-o", "ControlMaster=auto", "-o", "ControlPersist=30s", dest)
		if mode == openHtop {
			args = append(args, "htop")
		}
		return exec.CommandContext(ctx, "ssh", args...)
	}
	args = append(args, "-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ServerAliveInterval=10", "-o", "ServerAliveCountMax=2", dest, fmt.Sprintf("sh -s -- %d", interval))
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Stdin = strings.NewReader(script)
	return cmd
}

// Retain only a bounded diagnostic even on a long-lived connection.
type diagnostic string

const (
	loginRequired = "login required"
	sshTimeout    = "SSH timed out"
)

func (d *diagnostic) Write(b []byte) (int, error) {
	s := string(*d) + string(b)
	if len(s) > 4096 {
		s = s[len(s)-4096:]
	}
	*d = diagnostic(s)
	return len(b), nil
}
func (d diagnostic) message(fallback string) string {
	s := strings.TrimSpace(string(d))
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "identification has changed"), strings.Contains(lower, "host key has changed"):
		return "host key changed — verify fingerprint"
	case strings.Contains(lower, "host key is known"), strings.Contains(lower, "host key verification failed"):
		return "unknown host key — Enter to verify"
	case strings.Contains(lower, "permission denied"):
		return loginRequired
	case strings.Contains(lower, "connection refused"):
		return "SSH connection refused"
	case strings.Contains(lower, "timed out"):
		return sshTimeout
	}
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	s = strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return fallback
	}
	return s
}

type row struct {
	peer
	metrics
	socket string
	retry  chan struct{}
	state  string
	cancel context.CancelFunc
}
type update struct {
	r     *row
	m     metrics
	state string
}

func (r *row) monitor(ctx context.Context, interval int, out chan<- update) {
	send := func(m metrics, state string) {
		select {
		case out <- update{r, m, state}:
		case <-ctx.Done():
		}
	}
	for ctx.Err() == nil {
		state := r.stream(ctx, interval, send)
		send(metrics{}, state)
		select {
		case <-ctx.Done():
			return
		case <-r.retry:
		case <-time.After(15 * time.Second):
		}
	}
}

func (r *row) stream(ctx context.Context, interval int, send func(metrics, string)) string {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := r.peer.target(ctx).command(ctx, sampleMetrics, interval, r.socket)
	var diag diagnostic
	cmd.Stderr = &diag
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		if r.local {
			return "local sampler unavailable"
		}
		return "ssh unavailable"
	}
	timeout := time.Duration(interval*2+12) * time.Second
	timer := time.AfterFunc(timeout, cancel)
	defer timer.Stop()
	scanner := bufio.NewScanner(pipe)
	var prev metrics
	for scanner.Scan() {
		m, err := parse(scanner.Text(), r.mac, prev)
		if err != nil {
			cancel()
			cmd.Wait()
			return "invalid metrics"
		}
		timer.Reset(timeout)
		send(m, "")
		prev = m
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		if !r.local {
			return sshTimeout
		}
		return "timeout"
	}
	if !r.local && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 255 {
		return diag.message("ssh failed")
	}
	if err != nil {
		return diag.message("sampler failed")
	}
	return "disconnected"
}

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var color = os.Getenv("NO_COLOR") == ""

func paint(code int, s string) string {
	if !color {
		return s
	}
	return fmt.Sprintf("\033[%dm%s\033[0m", code, s)
}
func meterWidth(n, labelWidth int) int {
	if n == 0 {
		return labelWidth
	}
	return n + 1 + labelWidth
}
func meter(value float64, n int, label string) string {
	if n == 0 {
		return label
	}
	// Never convert a non-finite or out-of-range fill count to an integer.
	if math.IsNaN(value) {
		value = 0
	}
	value = min(100, max(0, value))
	filled := int(math.Round(value * float64(n) / 100))
	code := 32
	if value >= 90 {
		code = 31
	} else if value >= 70 {
		code = 33
	}
	return paint(code, strings.Repeat("━", filled)) + paint(90, strings.Repeat("─", n-filled)) + " " + label
}
func percent(v float64, n int) string {
	if v < 0 {
		return strings.Repeat(" ", meterWidth(n, 4))
	}
	label := fmt.Sprintf("%3.0f%%", v)
	// Move one padding cell to the column gap, keeping room for 100%.
	if n > 0 && label[0] == ' ' {
		label = label[1:] + " "
	}
	return meter(v, n, label)
}
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Keep the header count and status marker in sync. Tailscale presence
// alone still permits retrying SSH, even when a peer has timed out.
func (r *row) countsAsOnline() bool {
	return r.online && r.state != sshTimeout && r.state != "connecting"
}

func (r *row) format(selected bool, width int) string {
	n := 0
	if width >= 96 {
		n = 10
	} else if width >= 77 {
		n = 5
	}
	// Reserve space for the optional columns before sizing the hostname.
	cpuWidth, ramWidth := meterWidth(n, 4), meterWidth(n, 11)
	hostGap := " "
	cpuHeader, ramHeader, gpuHeader := "CPU", "RAM (GiB)", "GPU"
	if n == 0 {
		hostGap = "  "
		cpuHeader, ramHeader, gpuHeader = " CPU", " RAM (GiB)", " GPU"
	}
	fixed := 4 + len(hostGap) + 2*cpuWidth + ramWidth + 4
	cores, platform := "", ""
	if width >= 52 {
		fixed += 7
		cores = "CORES  "
		if r != nil {
			cores = fmt.Sprintf("%5d  ", r.cores)
		}
	}
	if width >= 64 {
		fixed += 15
		platform = "  OS/ARCH"
		if r != nil {
			osName := "Linux"
			if r.mac {
				osName = "macOS"
			}
			arch := r.arch
			if arch == "arm64" {
				arch = "aarch64"
			}
			platform = "  " + osName + "/" + clip(arch, 7)
		}
	}
	// Spend spare width on separation only after the hostname fits.
	gap := "  "
	if n > 0 {
		extra := min(3, max(0, width-fixed-20))
		gap += strings.Repeat(" ", extra)
		fixed += extra
	}
	nameWidth := min(20, max(7, width-fixed))
	if r == nil {
		return fmt.Sprintf("    %-*s%s%s%-*s%s%-*s  %-*s%s", nameWidth, "HOST", hostGap, cores, cpuWidth, cpuHeader, gap, ramWidth, ramHeader, cpuWidth, gpuHeader, platform)
	}
	marker := "  "
	if selected {
		marker = "› "
	}
	symbol, code := "●", 32
	if r.local {
		symbol = "◆"
	}
	if r.state != "" {
		code = 33
	}
	dot := paint(code, symbol)
	dim := !r.countsAsOnline()
	if dim {
		dot = "○"
	}
	name := clip(r.name, nameWidth)
	if n == 0 && len(r.name) > nameWidth {
		tail := nameWidth / 2
		name = r.name[:nameWidth-tail-1] + "…" + r.name[len(r.name)-tail:]
	}
	prefix := fmt.Sprintf("%s%s %-*s%s", marker, dot, nameWidth, name, hostGap)
	if r.state != "" {
		line := prefix + strings.Repeat(" ", len(cores)) + clip(r.state, width-nameWidth-4-len(hostGap)-len(cores))
		if dim {
			return paint(90, line)
		}
		return line
	}
	var ram string
	if r.total <= 0 {
		ram = strings.Repeat(" ", ramWidth)
	} else {
		const gib = 1 << 30
		label := fmt.Sprintf("%5.1f", float64(r.used)/gib) + paint(90, fmt.Sprintf("/%-5.1f", float64(r.total)/gib))
		ram = meter(100*float64(r.used)/float64(r.total), n, label)
	}
	return prefix + cores + fmt.Sprintf("%s%s%s  %s", percent(r.cpu, n), gap, ram, percent(float64(r.gpu), n)) + platform
}

type dashboard struct {
	help          *helpView
	rows          map[string]*row
	selected      *row
	local         *row
	order, notice string
	socketDir     string
}

func (d *dashboard) startLocal(ctx context.Context, interval int, out chan<- update) {
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(name, ".")
	if name == "" {
		name = "host"
	}
	d.local = &row{peer: peer{name: unsafeName.ReplaceAllString(name, "_"), local: true, online: true, mac: runtime.GOOS == "darwin"}, state: "sampling"}
	go d.local.monitor(ctx, interval, out)
}

func (d *dashboard) apply(ctx context.Context, inv inventory, c config, out chan<- update) {
	if inv.err != nil {
		d.notice = inv.err.Error()
		return
	}
	d.notice = ""
	for id, r := range d.rows {
		if p, ok := inv.peers[id]; !ok || p != r.peer {
			r.cancel()
			delete(d.rows, id)
		}
	}
	for id, p := range inv.peers {
		if d.rows[id] != nil {
			continue
		}
		child, cancel := context.WithCancel(ctx)
		key := sha256.Sum256([]byte(id + "|" + p.ip + "|" + p.user))
		r := &row{peer: p, state: "offline", cancel: cancel, socket: filepath.Join(d.socketDir, fmt.Sprintf("%x", key[:12]))}
		d.rows[id] = r
		if p.online {
			r.state = "connecting"
			r.retry = make(chan struct{}, 1)
			go r.monitor(child, c.Refresh, out)
		}
	}
}

// Closing tmux can also mean the user cancelled a pending SSH connection.
// Only an authenticated OpenSSH master leaves a reusable control socket.
func (r *row) afterSession() {
	if r.local || r.state == "" {
		return
	}
	if info, err := os.Stat(r.socket); err == nil && info.Mode()&os.ModeSocket != 0 {
		r.retryFailed()
	}
}

// Wake only failed monitors. A healthy stream already has current data.
func (r *row) retryFailed() {
	if r == nil || r.local || !r.online || r.state == "" || r.state == "connecting" {
		return
	}
	select {
	case r.retry <- struct{}{}:
		r.state = "connecting"
	default:
	}
}

func (d *dashboard) sorted() []*row {
	rows := make([]*row, 0, len(d.rows)+1)
	found := false
	if d.local != nil {
		rows = append(rows, d.local)
		found = d.selected == d.local
	}
	for _, r := range d.rows {
		rows = append(rows, r)
		found = found || r == d.selected
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.online != b.online {
			return a.online
		}
		if (a.state == "") != (b.state == "") {
			return a.state == ""
		}
		if d.order == "cpu" && a.cpu != b.cpu {
			return a.cpu > b.cpu
		}
		if d.order == "ram" && a.used != b.used {
			return a.used > b.used
		}
		if a.name == b.name {
			return a.ip < b.ip
		}
		return a.name < b.name
	})
	if !found {
		d.selected = nil
		if len(rows) > 0 {
			d.selected = rows[0]
		}
	}
	return rows
}
func (d *dashboard) headings(width int) string {
	header := (*row)(nil).format(false, width)
	// Use one padding cell for the sort indicator so columns stay aligned.
	switch d.order {
	case "cpu":
		return strings.Replace(header, "CPU  ", "CPU ↓", 1)
	case "ram":
		return strings.Replace(header, "RAM (GiB)  ", "RAM (GiB) ↓", 1)
	default:
		return strings.Replace(header, "HOST  ", "HOST ↑", 1)
	}
}

func (d *dashboard) draw() {
	size, err := unix.IoctlGetWinsize(0, unix.TIOCGWINSZ)
	if err != nil {
		return
	}
	w, h := int(size.Col), int(size.Row)
	if w < 40 || h < 6 {
		fmt.Print("\033[H\033[JResize to 40x6 or larger")
		return
	}
	if d.help != nil {
		fmt.Print(d.help.frame(w, h))
		return
	}
	rows := d.sorted()
	idx, online := 0, 0
	for i, r := range rows {
		if r == d.selected {
			idx = i
		}
		if r.countsAsOnline() {
			online++
		}
	}
	title := "silk  " + paint(90, fmt.Sprintf("%d/%d online", online, len(rows)))
	lines := []string{title, paint(90, d.headings(w))}
	limit := h - 4
	start := max(0, idx-limit+1)
	for _, r := range rows[start:min(len(rows), start+limit)] {
		lines = append(lines, r.format(r == d.selected, w))
	}
	msg := d.notice
	if msg == "" && len(rows) == 0 {
		msg = "No Linux or macOS peers found"
	}
	if msg == "" && d.selected != nil && d.selected.state == loginRequired {
		msg = "Enter to log in  ·  ? automatic login"
	}
	if msg == "" && d.selected != nil && d.selected.state == sshTimeout {
		msg = "Tailscale online · SSH timed out"
		if w >= 52 {
			msg += " · r to retry"
		}
	}
	help := "↑↓ select  enter ssh  h htop  c cpu  m ram  n name  r refresh  ? help  q quit"
	if w < 78 {
		help = "↑↓ move  enter ssh  h htop  r refresh  ? help  q quit"
	}
	if w < 54 {
		help = "↑↓ move  enter ssh  h htop  ? help  q quit"
	}
	if w < 43 {
		help = "↑↓ move  enter ssh  h htop  ? help  q"
	}
	// Clear stale rows, then place the two footer lines without scrolling.
	fmt.Printf("\033[H%s\033[K\r\n\033[J\033[%d;1H%s\033[%d;1H%s",
		strings.Join(lines, "\033[K\r\n"), h-1, clip(msg, w), h, paint(90, help))
}

func stty(args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = os.Stdin
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}
func closeSessions(dir string) {
	defer os.RemoveAll(dir)
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.Type()&os.ModeSocket == 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		exec.CommandContext(ctx, "ssh", "-F", "/dev/null", "-S", filepath.Join(dir, entry.Name()), "-O", "exit", "localhost").Run()
		cancel()
	}
}

func run() error {
	c, err := settings()
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("stty"); err != nil {
		return fmt.Errorf("install stty to run Silk")
	}
	saved, err := stty("-g")
	if err != nil {
		return fmt.Errorf("silk needs an interactive terminal")
	}
	dir, err := os.MkdirTemp("/tmp", "silk-")
	if err != nil {
		return err
	}
	defer closeSessions(dir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	dashboardMode := func() error {
		_, err := stty("-icanon", "-echo", "min", "1", "time", "0")
		return err
	}
	if err := dashboardMode(); err != nil {
		return err
	}
	// Silk owns the alternate screen for the entire run, including SSH and htop.
	fmt.Print("\033[?1049h\033[?25l")
	defer func() {
		stty(saved)
		fmt.Print("\033[?25h\033[?1049l")
	}()
	d := dashboard{socketDir: dir, rows: map[string]*row{}, order: "name", notice: "Discovering peers…"}
	inventories := make(chan inventory, 1)
	updates := make(chan update, 128)
	d.startLocal(ctx, c.Refresh, updates)
	fetching := false
	refresh := func() {
		if fetching {
			return
		}
		fetching = true
		go func() { inventories <- discover(ctx, c) }()
	}
	refresh()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	resize := make(chan os.Signal, 1)
	signal.Notify(resize, syscall.SIGWINCH)
	defer signal.Stop(resize)
	// Block on updates during a session. Only the dashboard may poll stdin.
	ready := make(chan struct{})
	close(ready)
	var dashboardInput <-chan struct{} = ready
	var sessionDone chan error
	var sessionRow *row
	defer func() {
		if sessionDone != nil {
			stop()
			<-sessionDone
		}
	}()
	dirty := true
	for ctx.Err() == nil {
		select {
		case err := <-sessionDone:
			sessionDone = nil
			dashboardInput = ready
			fmt.Print("\033[?25l")
			if e := dashboardMode(); e != nil {
				return e
			}
			if err != nil {
				d.notice = err.Error()
			} else {
				sessionRow.afterSession()
			}
			sessionRow = nil
			dirty = true
			continue
		case inv := <-inventories:
			fetching = false
			d.apply(ctx, inv, c, updates)
			dirty = true
			continue
		case u := <-updates:
			u.r.metrics = u.m
			u.r.state = u.state
			dirty = true
			continue
		case <-ticker.C:
			refresh()
			continue
		case <-resize:
			dirty = true
			continue
		case <-ctx.Done():
			return nil
		case <-dashboardInput:
			// Apply pending samples before polling the keyboard again.
			if len(updates) > 0 {
				continue
			}
		}
		if dirty {
			d.draw()
			dirty = false
		}
		fds := []unix.PollFd{{Fd: 0, Events: unix.POLLIN}}
		n, err := unix.Poll(fds, 150)
		if err == unix.EINTR || (err == nil && n == 0) {
			continue
		}
		if err != nil {
			return err
		}
		var buf [32]byte
		n, err = os.Stdin.Read(buf[:])
		if err != nil {
			return err
		}
		dirty = true
		key := string(buf[:n])
		if d.help != nil {
			d.help = d.help.handle(key)
			continue
		}
		rows := d.sorted()
		switch key {
		case "?":
			d.help = openHelp(ctx, d.selected, d.local.name, c.ReturnKey)
		case "q":
			return nil
		case "c":
			d.order = "cpu"
		case "m":
			d.order = "ram"
		case "n":
			d.order = "name"
		case "r":
			for _, r := range d.rows {
				r.retryFailed()
			}
			refresh()
		case "\033[A", "k", "\033[B", "j":
			delta := 1
			if buf[n-1] == 'A' || buf[0] == 'k' {
				delta = -1
			}
			for i, r := range rows {
				if r == d.selected {
					d.selected = rows[max(0, min(len(rows)-1, i+delta))]
					break
				}
			}
		case "\n", "\r", "h":
			r := d.selected
			if r == nil || !r.online {
				continue
			}
			if _, err := exec.LookPath("tmux"); err != nil {
				d.notice = "Install tmux to open sessions (brew install tmux)"
				continue
			}
			if buf[0] == 'h' && r.local {
				if _, err := exec.LookPath("htop"); err != nil {
					d.notice = "Install htop locally (brew install htop)"
					continue
				}
			}
			mode := openShell
			if buf[0] == 'h' {
				mode = openHtop
			}
			p := r.peer.target(ctx)
			program := p.command(ctx, mode, c.Refresh, r.socket)
			if _, err := stty(saved); err != nil {
				return err
			}
			fmt.Print("\033[?25h")
			dashboardInput = nil
			sessionRow = r
			sessionDone = make(chan error, 1)
			go func(done chan<- error) { done <- runSession(ctx, dir, d.local.name, p, c.ReturnKey, program.Args) }(sessionDone)
		}
	}
	return nil
}
func main() {
	if err := cli(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sample(t *testing.T, script string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-s", "--", "3")
	cmd.Stdin = strings.NewReader(script)
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, data)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}
func TestLinux(t *testing.T) {
	for _, arch := range []string{"x86_64", "aarch64"} {
		t.Run(arch, func(t *testing.T) { checkLinuxSampler(t, arch) })
	}
}

func checkLinuxSampler(t *testing.T, arch string) {
	t.Helper()
	dir := t.TempDir()
	for file, data := range map[string]string{
		"stat":    "cpu  10 10 20 50 10 0 0 0 9 1\ncpu0 1\ncpu1 2\nintr 2\n",
		"meminfo": "MemTotal: 1024 kB\nMemAvailable: 256 kB\n"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	script := "uname(){ echo " + arch + "; }\n" + strings.ReplaceAll(linuxScript, "/proc/", dir+"/")
	lines := sample(t, `
sleep(){
 echo "delay $1"
 count=$((count+1))
 if [ "$count" = 2 ]; then exit 0; fi
}
`+script)
	if len(lines) != 4 || lines[1] != "delay 0.25" || lines[3] != "delay 3" {
		t.Fatal(lines)
	}
	first, err := parse(lines[0], false, metrics{})
	if err != nil || first.ticks != 100 || first.cpu != -1 || first.cores != 2 || first.used != 786432 || first.arch != arch {
		t.Fatal(lines, err)
	}
	m, err := parse("2 200 135 786432 1048576 "+arch+" -1", false, first)
	if err != nil || m.cpu != 25 || m.gpu != -1 {
		t.Fatal(m, err)
	}
}
func TestMac(t *testing.T) {
	for _, arch := range []string{"arm64", "x86_64"} {
		for _, fast := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/fast=%t", arch, fast), func(t *testing.T) {
				checkMacSampler(t, arch, fast)
			})
		}
	}
}

func checkMacSampler(t *testing.T, arch string, fast bool) {
	t.Helper()
	mock := "osascript(){ return 1; }\n"
	if fast {
		mock = "osascript(){ echo 60; }\n"
	}
	pageSize, gpu := 16384, 42
	if arch == "x86_64" {
		pageSize, gpu = 4096, -1
	}
	lines := sample(t, mock+`
sysctl(){ case "$2" in hw.logicalcpu) echo 10;; hw.memsize) echo 17179869184;; *) echo '{ sec = 1000, usec = 0 }';; esac; }
uname(){ echo `+arch+`; }
iostat(){
 echo ' cpu load average'
 echo '1 2 3 4 6 90 1 2 3'
 case "$*" in
 '-w 1 -c 2') echo '1 2 3 10 20 70 1 2 3';;
 '-w 3') echo '1 2 3 20 30 50 1 2 3';;
 esac
}
ioreg(){ echo ' "PerformanceStatistics" = {"Device Utilization %"=42,"other"=5}'; }
vm_stat(){
 echo 'Mach Virtual Memory Statistics: (page size of `+fmt.Sprint(pageSize)+` bytes)'
 echo 'Anonymous pages: 500.'
 echo 'Pages wired down: 100.'
 echo 'Pages occupied by compressor: 10.'
}
`+macScript)
	if len(lines) != 3 {
		t.Fatal(lines)
	}
	first, err := parse(lines[0], true, metrics{})
	if err != nil || first.cpu != -1 || first.gpu != gpu || first.used != int64(610*pageSize) || first.arch != arch {
		t.Fatal(lines, err)
	}
	m, err := parse(lines[1], true, first)
	want := "30"
	if fast {
		want = "40"
	}
	if err != nil || fmt.Sprintf("%.0f", m.cpu) != want {
		t.Fatal(m, err)
	}
	next, err := parse(lines[2], true, m)
	if err != nil || next.cpu != 50 {
		t.Fatal(lines, err)
	}
}
func TestInventory(t *testing.T) {
	inv := decode([]byte(`{"BackendState":"Running","Peer":{
 "1":{"OS":"macOS","DNSName":"macmini.tail.net.","TailscaleIPs":["100.64.0.1"],"Online":true},
 "2":{"OS":"linux","HostName":"skip","TailscaleIPs":["100.64.0.2"]},
 "3":{"OS":"iOS","TailscaleIPs":["100.64.0.3"]}}}`), config{Exclude: []string{"skip"}})
	if len(inv.peers) != 1 || inv.peers["1"].name != "macmini" || !inv.peers["1"].mac {
		t.Fatal(inv)
	}
}
func TestWidths(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	r := &row{peer: peer{name: "a-long-machine-name", online: true}, metrics: metrics{cores: 12, used: 8 << 30, total: 16 << 30, cpu: 25, gpu: -1, arch: "aarch64"}}
	for w := 40; w <= 120; w++ {
		line := r.format(true, w)
		header := (*row)(nil).format(false, w)
		if len([]rune(header)) > w || strings.Contains(header, "CORES") != (w >= 52) || strings.Contains(header, "OS/ARCH") != (w >= 64) || strings.Contains(line, " 12  ") != (w >= 52) || strings.Contains(line, "Linux/aarch64") != (w >= 64) {
			t.Fatal(w, header, line)
		}
		if len([]rune(line)) > w || strings.Count(line, "%") != 1 {
			t.Fatal(w, line)
		}
	}
}

func TestSSHName(t *testing.T) {
	p := peer{ip: "100.64.0.1", dnsLabel: "shonie-server", keyAlias: "shonie-server"}
	for _, mode := range []action{openShell, openHtop, sampleMetrics} {
		cmd := p.command(context.Background(), mode, 3, "")
		args := strings.Join(cmd.Args, " ")
		if !strings.Contains(args, "HostName=100.64.0.1 -o HostKeyAlias=shonie-server") || (mode == sampleMetrics && !strings.Contains(args, "StrictHostKeyChecking=yes")) {
			t.Fatal(args)
		}
	}
}
func TestSSHFailure(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\necho 'No ED25519 host key is known for server and you have requested strict checking.' >&2\necho 'Host key verification failed.' >&2\nexit 255\n"), 0700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	r := row{peer: peer{ip: "100.64.0.1"}}
	if got := r.stream(context.Background(), 3, nil); !strings.Contains(got, "unknown host") {
		t.Fatal(got)
	}
	if got := diagnostic("REMOTE HOST IDENTIFICATION HAS CHANGED!\nHost key verification failed.").message(""); !strings.Contains(got, "changed") {
		t.Fatal(got)
	}
}

func TestLoginReuse(t *testing.T) {
	p := peer{ip: "100.64.0.1", dnsLabel: "macmini"}
	for _, mode := range []action{openShell, openHtop, sampleMetrics} {
		cmd := p.command(context.Background(), mode, 3, "/tmp/test-socket")
		args := strings.Join(cmd.Args, " ")
		if !strings.Contains(args, "-S /tmp/test-socket") {
			t.Fatal(args)
		}
		if mode != sampleMetrics && (!strings.Contains(args, "ControlPersist=30s") || !strings.Contains(args, "macmini") || !strings.Contains(args, "StrictHostKeyChecking=ask")) {
			t.Fatal(args)
		}
		if mode == sampleMetrics && !strings.Contains(args, "BatchMode=yes") {
			t.Fatal(args)
		}
	}
}

func TestLocalRow(t *testing.T) {
	local := &row{peer: peer{name: "zzzz", online: true, local: true}}
	d := dashboard{local: local, rows: map[string]*row{"remote": {peer: peer{name: "a", online: true}, metrics: metrics{cpu: 100, used: 1024}}}}
	d.selected = local
	for _, order := range []string{"name", "cpu", "ram"} {
		d.order = order
		if d.sorted()[1] != local || d.selected != local {
			t.Fatal(order)
		}
	}
	local.cpu = 50
	d.rows["remote"].cpu = 20
	d.order = "cpu"
	if d.sorted()[0] != local {
		t.Fatal("CPU sort")
	}
	for _, state := range []string{"", "sampling"} {
		local.state = state
		line := local.format(true, 80)
		if !strings.Contains(line, "◆") || strings.Contains(line, "(local)") || !strings.Contains(line, local.name) {
			t.Fatal(line)
		}
	}
	d.apply(context.Background(), inventory{err: fmt.Errorf("unavailable")}, config{}, nil)
	if d.sorted()[1] != local {
		t.Fatal("local row lost")
	}
	for _, mac := range []bool{true, false} {
		local.mac = mac
		cmd := local.command(context.Background(), sampleMetrics, 3, "")
		if cmd.Path != "/bin/sh" || cmd.Args[3] != "3" {
			t.Fatal(cmd.Args)
		}
		if got := local.command(context.Background(), openHtop, 3, "").Args; len(got) != 1 || got[0] != "htop" {
			t.Fatal(got)
		}
	}
}

func TestRAMAlignment(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	for _, width := range []int{64, 80, 99} {
		header := (*row)(nil).format(false, width)
		if !strings.Contains(header, "RAM (GiB)") {
			t.Fatal(header)
		}
		slash := -1
		for _, sample := range []struct {
			name        string
			used, total float64
		}{
			{"shonie-macmini", 6.4, 24}, {"shonie-server", 10.4, 61.3}, {"xps13", 3.3, 7},
		} {
			r := row{peer: peer{name: sample.name, online: true}, metrics: metrics{used: int64(sample.used * (1 << 30)), total: int64(sample.total * (1 << 30)), gpu: -1}}
			line := r.format(false, width)
			if !strings.Contains(line, fmt.Sprintf("%5.1f/%-5.1f", sample.used, sample.total)) {
				t.Fatal(line)
			}
			pos := len([]rune(strings.Split(line, "/")[0]))
			if slash >= 0 && pos != slash {
				t.Fatal(line)
			}
			slash = pos
			if width == 99 {
				t.Log(line)
			}
		}
	}
}

func TestPlatformAlignment(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	r := &row{peer: peer{name: "macmini", mac: true, online: true}, metrics: metrics{cores: 12, used: 22 << 30, total: 24 << 30, cpu: 7, arch: "arm64"}}
	for w := 64; w <= 120; w++ {
		header := (*row)(nil).format(false, w)
		for _, gpu := range []int{-1, 0, 100} {
			r.gpu = gpu
			line := r.format(true, w)
			prefix, ok := strings.CutSuffix(line, "macOS/aarch64")
			if !ok || len([]rune(prefix)) != strings.Index(header, "OS/ARCH") {
				t.Fatalf("width %d GPU %d\n%s\n%s", w, gpu, header, line)
			}
		}
	}
}

func TestSessionActions(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	ctx := context.Background()
	for _, tc := range []struct {
		local bool
		mode  action
		want  string
	}{
		{true, openShell, "/bin/zsh -i"}, {true, openHtop, "htop"},
		{false, openShell, " server"}, {false, openHtop, " server htop"},
	} {
		p := peer{local: tc.local, ip: "100.64.0.1", dnsLabel: "server"}
		cmd := p.command(ctx, tc.mode, 3, "socket")
		if !strings.HasSuffix(strings.Join(cmd.Args, " "), tc.want) {
			t.Fatal(cmd.Args)
		}
	}
}

func TestSessionIsolation(t *testing.T) {
	t.Setenv("TMUX", "outer")
	t.Setenv("TMUX_PANE", "%4")
	cmd := privateTmux(context.Background(), "/tmp/private", "new-session")
	if strings.Join(cmd.Args, " ") != "tmux -u -S /tmp/private new-session" {
		t.Fatal(cmd.Args)
	}
	for _, v := range cmd.Env {
		if strings.HasPrefix(v, "TMUX=") || strings.HasPrefix(v, "TMUX_PANE=") {
			t.Fatal("leaked outer terminal")
		}
	}
	for _, tc := range []struct{ key, binding, label string }{{"Ctrl+]", "C-]", "^]"}, {"Ctrl+g", "C-g", "^G"}} {
		conf, err := sessionConfig("macmini", peer{name: "server"}, tc.key)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"terminal-overrides ',*:smcup@:rmcup@'",
			"terminal-features ',screen*:clipboard,tmux*:clipboard'",
			"set -s set-clipboard on",
			"prefix None", "macmini", "→", "server", tc.label + " return",
			"bind-key -n '" + tc.binding + "' kill-session",
		} {
			if !strings.Contains(conf, want) {
				t.Fatal(conf)
			}
		}
	}
	if _, err := sessionConfig("macmini", peer{}, "Ctrl+]\nkill-server"); err == nil {
		t.Fatal("invalid key accepted")
	}
}

func TestSessionIdentity(t *testing.T) {
	prev := color
	defer func() { color = prev }()
	for _, colored := range []bool{true, false} {
		color = colored
		for _, local := range []bool{true, false} {
			name := "server"
			want := "macmini → server"
			if colored {
				want = "#[fg=colour245]macmini #[fg=colour110]→ #[default]server"
			}
			if local {
				name = "macmini"
				want = "◆ macmini"
			}
			conf, err := sessionConfig("macmini", peer{name: name, local: local}, "Ctrl+]")
			if err != nil || !strings.Contains(conf, "' "+want+"#[align=right]^] return '") {
				t.Fatal(conf, err)
			}
		}
	}
}

func TestSilkConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir := filepath.Join(home, ".config", "silk")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("refresh = 5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := settings()
	if err != nil || c.Refresh != 5 {
		t.Fatal(c, err)
	}
}

func TestDashboardHeadingsAndMeters(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	if got := meter(30, 10, "30%"); got != "━━━─────── 30%" {
		t.Fatal(got)
	}
	for order, label := range map[string]string{"name": "HOST ↑", "cpu": "CPU ↓", "ram": "RAM (GiB) ↓"} {
		d := dashboard{order: order}
		for width := 40; width <= 120; width++ {
			header := d.headings(width)
			plain := (*row)(nil).format(false, width)
			if !strings.Contains(header, label) || len([]rune(header)) != len(plain) {
				t.Fatal(width, header)
			}
		}
	}
}

func TestOfflineRowColor(t *testing.T) {
	prev := color
	defer func() { color = prev }()
	r := row{peer: peer{name: "xps13"}, state: "offline"}
	for _, selected := range []bool{true, false} {
		color = false
		plain := r.format(selected, 80)
		color = true
		if got := r.format(selected, 80); got != paint(90, plain) || !strings.Contains(plain, "○ xps13") || !strings.HasSuffix(plain, "offline") {
			t.Fatal(got)
		}
	}
}

func TestRAMTotalColor(t *testing.T) {
	prev := color
	defer func() { color = prev }()
	color = true
	r := row{peer: peer{online: true}, metrics: metrics{used: 6 << 30, total: 24 << 30, gpu: -1}}
	for _, width := range []int{48, 80, 100} {
		if got := r.format(false, width); !strings.Contains(got, "  6.0"+paint(90, "/24.0 ")) {
			t.Fatal(got)
		}
	}
}

func TestMetricSpacing(t *testing.T) {
	prev := color
	defer func() { color = prev }()
	color = false
	r := row{peer: peer{name: "shonie-macmini", online: true, mac: true}, metrics: metrics{cores: 12, used: 6 << 30, total: 24 << 30, gpu: 0, arch: "aarch64"}}
	for w := 40; w <= 120; w++ {
		header := (*row)(nil).format(false, w)
		for _, v := range []float64{1, 12, 100} {
			r.cpu = v
			line := r.format(false, w)
			if len([]rune(line)) > w {
				t.Fatal(w, line)
			}
			if w < 77 {
				continue
			}
			cells := []rune(line)
			ram := strings.Index(header, "RAM (GiB)")
			gpu := strings.Index(header, "GPU")
			if cells[ram] != '━' || cells[gpu] != '─' {
				t.Fatal(w, header, line)
			}
			cpu := string(cells[strings.Index(header, "CPU"):ram])
			if !strings.Contains(cpu, fmt.Sprintf(" %2.0f%%", v)) || !strings.HasSuffix(cpu, "  ") {
				t.Fatal(w, cpu)
			}
			if w == 80 || w == 110 {
				t.Log(line)
			}
		}
	}
}

func TestLoginRequired(t *testing.T) {
	for message, want := range map[diagnostic]string{
		"user@host: Permission denied (publickey,password).":      "login required",
		"ssh: connect to host server port 22: Connection refused": "SSH connection refused",
	} {
		if got := message.message("ssh failed"); got != want {
			t.Errorf("%s: got %q, want %q", message, got, want)
		}
	}
}

func TestRetryAfterSSHLogin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("SESSION", filepath.Join(dir, "session"))
	err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(`#!/bin/sh
if [ ! -f "$SESSION" ]; then
 echo "Permission denied" >&2
 exit 255
fi
echo "8 100 50 1073741824 8589934592 x86_64 -1"
`), 0700)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	d := dashboard{rows: map[string]*row{}, socketDir: dir}
	out := make(chan update)
	d.apply(ctx, inventory{peers: map[string]peer{"server": {online: true, ip: "100.64.0.1"}}}, config{Refresh: 3}, out)
	r := d.rows["server"]
	done := func() {
		select {
		case u := <-out:
			if u.r != r {
				t.Fatal("row replaced")
			}
			r.state, r.metrics = u.state, u.m
		case <-ctx.Done():
			t.Fatal("monitor did not retry immediately")
		}
	}
	done()
	if r.state != loginRequired {
		t.Fatal(r.state)
	}
	if err := os.WriteFile(os.Getenv("SESSION"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	r.retryFailed()
	if r.state != "connecting" {
		t.Fatal(r.state)
	}
	done()
	if r.state != "" || r.cores != 8 {
		t.Fatal(r.state, r.metrics)
	}
	r.retryFailed()
	if r.state != "" || len(r.retry) != 0 {
		t.Fatal("healthy monitor should not restart")
	}
}

func TestCompactColumns(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	d := dashboard{order: "name"}
	r := row{peer: peer{name: "shonie-macmini", online: true, local: true, mac: true}, metrics: metrics{cores: 12, cpu: 2, gpu: 0, used: 6 << 30, total: 24 << 30, arch: "aarch64"}}
	for w := 40; w < 77; w++ {
		header := d.headings(w)
		line := []rune(r.format(true, w))
		for _, key := range []string{"CPU", "GPU"} {
			if line[len([]rune(header[:strings.Index(header, key)]))+2] != '%' {
				t.Fatal(w, header, string(line))
			}
		}
		if line[len([]rune(header[:strings.Index(header, "RAM (GiB)")]))+4] != '/' {
			t.Fatal(w, header, string(line))
		}
		if w == 41 || w == 52 || w == 64 {
			t.Logf("\n%s\n%s", header, string(line))
		}
	}
}

func TestCancelledConnection(t *testing.T) {
	prev := color
	color = true
	defer func() { color = prev }()
	r := &row{peer: peer{name: "macbook-air", online: true}, state: diagnostic("ssh: connect to host example port 22: Operation timed out").message("ssh failed"), socket: filepath.Join(t.TempDir(), "missing"), retry: make(chan struct{}, 1)}
	r.afterSession()
	if r.state != sshTimeout || len(r.retry) != 0 {
		t.Fatal("cancelled SSH was treated as a login")
	}
	line := r.format(true, 100)
	if !strings.Contains(line, "○ macbook-air") || !strings.HasPrefix(line, "\033[90m") {
		t.Fatal(line)
	}
	r.state = loginRequired
	if !strings.Contains(r.format(true, 100), paint(33, "●")) {
		t.Fatal("expected yellow login indicator")
	}
}

func TestPanePreservesPrompt(t *testing.T) {
	const prompt = "user@host's password: "
	output, err := exec.Command("/bin/sh", "-c", runInPane, "silk", "printf", "%s", prompt).CombinedOutput()
	if err != nil || string(output) != prompt {
		t.Fatal(string(output), err)
	}
}

// Use OpenSSH's offline config expansion to check the actual argv for
// monitoring, shells and htop. No network or user SSH files are needed.
func TestHostRulesWithIPTrust(t *testing.T) {
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("OpenSSH not installed")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not installed")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("TEST_SSH", ssh)
	config := filepath.Join(dir, "config")
	t.Setenv("TEST_CONFIG", config)
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	wrapper := filepath.Join(dir, "ssh")
	write(wrapper, "#!/bin/sh\nexec \"$TEST_SSH\" -F \"$TEST_CONFIG\" \"$@\"\n")
	if err := os.Chmod(wrapper, 0700); err != nil {
		t.Fatal(err)
	}
	hosts := filepath.Join(dir, "hosts")
	ctx := context.Background()
	for _, tc := range []struct{ port, known, alias, custom string }{
		{"22", "100.64.0.1", "", ""},
		{"22", "server", "server", ""},
		{"2222", "[100.64.0.1]:2222", "", ""},
		{"2222", "[server]:2222", "[server]:2222", ""},
		{"2222", "100.64.0.1", "[server]:2222", ""},
		{"22", "trusted", "trusted", "HostKeyAlias trusted"},
	} {
		write(config, fmt.Sprintf("Host server\n User alex\n IdentityFile /tmp/example-key\n HostName ignored.invalid\n Port %s\n UserKnownHostsFile %s\n GlobalKnownHostsFile none\n %s\n", tc.port, hosts, tc.custom))
		write(hosts, tc.known+" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n")
		if out, err := exec.Command("ssh-keygen", "-H", "-f", hosts).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		p := peer{ip: "100.64.0.1", dnsLabel: "server"}
		if got := loginHint(ctx, p); got != "ssh-copy-id alex@server" {
			t.Fatal(got)
		}
		for _, mode := range []action{openShell, openHtop, sampleMetrics} {
			if mode == openHtop {
				p.user = "ubuntu"
			} else {
				p.user = ""
			}
			args := p.target(ctx).command(ctx, mode, 3, "").Args
			data, err := exec.Command("ssh", append([]string{"-G"}, args[1:]...)...).Output()
			if err != nil {
				t.Fatal(args, err)
			}
			parsed := map[string]string{}
			for _, line := range strings.Split(string(data), "\n") {
				k, v, _ := strings.Cut(line, " ")
				parsed[k] = v
			}
			wantUser := "alex"
			if mode == openHtop {
				wantUser = "ubuntu"
			}
			for k, v := range map[string]string{"host": "server", "hostname": p.ip, "hostkeyalias": tc.alias, "identityfile": "/tmp/example-key", "user": wantUser, "port": tc.port} {
				if parsed[k] != v {
					t.Fatalf("%+v: %s = %q, want %q; args %q", tc, k, parsed[k], v, args)
				}
			}
		}
	}
}

func TestOnlineCountMatchesMarkers(t *testing.T) {
	air := &row{peer: peer{online: true, name: "macbook-air"}}
	rows := []*row{
		{peer: peer{local: true, online: true}, metrics: metrics{total: 1}},
		{peer: peer{online: true}, metrics: metrics{total: 1}},
		{peer: peer{online: true}, state: loginRequired},
		air,
		{state: "offline"},
	}
	for _, tc := range []struct {
		state string
		want  int
	}{{"connecting", 3}, {sshTimeout, 3}, {loginRequired, 4}, {"", 4}} {
		air.state = tc.state
		air.total = 1
		count := 0
		for _, r := range rows {
			if r.countsAsOnline() {
				count++
			}
			if strings.Contains(r.format(false, 90), "○") == r.countsAsOnline() {
				t.Fatalf("marker mismatch for %q", r.state)
			}
		}
		if count != tc.want {
			t.Errorf("state %q: got %d/5, want %d/5", tc.state, count, tc.want)
		}
	}
}

func TestMissingRAM(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	r := row{peer: peer{local: true, online: true}, metrics: metrics{cpu: 50, gpu: 25}}
	for _, w := range []int{48, 80, 100} {
		header := (*row)(nil).format(false, w)
		line := []rune(r.format(true, w))
		ram := string(line[strings.Index(header, "RAM"):strings.Index(header, "GPU")])
		if strings.TrimSpace(ram) != "" || !strings.Contains(string(line), "25%") {
			t.Fatalf("width %d: %s", w, string(line))
		}
	}
}

func TestMeterBounds(t *testing.T) {
	prev := color
	color = false
	defer func() { color = prev }()
	for _, value := range []float64{-100, 101, 200, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := meter(value, 5, "x"); len([]rune(got)) != 7 {
			t.Errorf("%v: %q", value, got)
		}
	}
}

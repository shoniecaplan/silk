package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpLogin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\n[ \"$1\" = -G ] && echo 'user alex'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	r := &row{peer: peer{name: "server", dnsLabel: "server", ip: "100.64.0.2"}}
	v := openHelp(context.Background(), r, "macmini", "Ctrl+g")
	frame := v.frame(80, 24)
	for _, label := range []string{"Run this command on macmini", "Enable it on server.", "Option A · SSH key", "Option B · Tailscale SSH"} {
		if !strings.Contains(frame, label) {
			t.Fatal(frame)
		}
	}
	if !strings.Contains(frame, "ssh-copy-id alex@server") || !strings.Contains(frame, "Ctrl+g  Return to Silk") {
		t.Fatal(frame)
	}
	r.user = "ubuntu"
	r.dnsLabel = ""
	if got := loginHint(context.Background(), r.peer); got != "ssh-copy-id ubuntu@100.64.0.2" {
		t.Fatal(got)
	}
	r.user = "oops; command"
	if strings.Contains(loginHint(context.Background(), r.peer), "ssh-copy-id") {
		t.Fatal("unsafe command")
	}
	r.local = true
	if strings.Contains(openHelp(context.Background(), r, "macmini", "Ctrl+]").frame(80, 24), "ssh-copy-id") {
		t.Fatal("local SSH hint")
	}
}

func TestCompactHelp(t *testing.T) {
	v := openHelp(context.Background(), &row{peer: peer{name: "server", ip: "100.64.0.2", user: "alex"}}, "macmini", "Ctrl+]")
	if frame := v.frame(40, 6); !strings.Contains(frame, "↑↓ scroll") || !strings.Contains(frame, "ssh-copy-id alex@100.64.0.2") {
		t.Fatal(frame)
	}
	for range 20 {
		v = v.handle("j")
	}
	if frame := v.frame(40, 6); !strings.Contains(frame, "Ctrl+]  Return to Silk") {
		t.Fatal(frame)
	}
	if v.handle("\033") != nil || v.handle("?") != nil {
		t.Fatal("help stayed open")
	}
}

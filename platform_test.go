package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNativeSampler(t *testing.T) {
	if os.Getenv("SILK_TEST_NATIVE") != "1" {
		t.Skip("set SILK_TEST_NATIVE=1 to sample the host")
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	mac := runtime.GOOS == "darwin"
	if mac && runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r := row{peer: peer{local: true, online: true, mac: mac}}
	var samples []metrics
	state := r.stream(ctx, 1, func(m metrics, _ string) {
		samples = append(samples, m)
		if len(samples) == 3 {
			cancel()
		}
	})
	if len(samples) < 3 {
		t.Fatalf("sampler stopped after %d samples: %s", len(samples), state)
	}
	for i, m := range samples {
		if m.arch != arch || m.total <= 0 || m.cores <= 0 {
			t.Fatalf("sample %d: expected %s and valid host metrics, got %+v", i, arch, m)
		}
		if i == 0 && m.cpu != -1 || i > 0 && !(m.cpu >= 0 && m.cpu <= 100) {
			t.Fatalf("sample %d: unexpected CPU %v", i, m.cpu)
		}
		r.metrics = m
		for _, width := range []int{40, 64, 77, 96} {
			line := r.format(true, width)
			if strings.Contains(line, "NaN") || strings.Contains(line, "Inf") {
				t.Fatalf("sample %d: %q", i, line)
			}
		}
	}
}

func TestLinuxCounterEdges(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ticks, idle int64
		want        float64
	}{
		{"unchanged", 0, 0, -1},
		{"reset", -100, -50, -1},
		{"idle regressed", 4, -1, 100},
		{"idle jumped", 4, 5, 0},
		{"small delta on large counters", 4, 3, 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const ticks, idle = 1 << 54, 1 << 53
			prev := metrics{ticks: ticks - tc.ticks, idle: idle - tc.idle}
			line := fmt.Sprintf("8 %d %d 1 2 aarch64 -1", ticks, idle)
			m, err := parse(line, false, prev)
			if err != nil || m.cpu != tc.want {
				t.Fatalf("CPU = %v, want %v, err = %v", m.cpu, tc.want, err)
			}
		})
	}
}

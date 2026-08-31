package main

import (
	"strings"
	"testing"
	"time"
)

func TestParsePercent(t *testing.T) {
	got, err := parsePercent("26.70 %")
	if err != nil {
		t.Fatal(err)
	}
	if got != 26.70 {
		t.Fatalf("got %v", got)
	}
}

func TestRenderWidget(t *testing.T) {
	s := qnapStatus{
		CPU:        4.2,
		SystemTemp: 48,
		FanRPM:     1864,
		Volume:     volumeStatus{TotalGiB: 2770.5, FreeGiB: 1348.3, UsedGiB: 1422.2, UsedPercent: 51.3, Status: "Ready"},
		Disks:      []diskStatus{{Name: "HDD1", Temperature: 36, Health: "GOOD"}, {Name: "HDD2", Temperature: 33, Health: "GOOD"}},
		UpdatedAt:  time.Now(),
	}
	out := renderWidget(s, nil)
	for _, want := range []string{"4.2%", "48°C", "51.3%", "1864", "1422.2 GiB / 2770.5 GiB", "HDD1", "GOOD · 36°C"} {
		if !strings.Contains(out, want) {
			t.Fatalf("widget missing %q: %s", want, out)
		}
	}
}

func TestRenderWidgetEscapesSNMPStrings(t *testing.T) {
	s := qnapStatus{Volume: volumeStatus{Status: `<script>alert(1)</script>`}, Disks: []diskStatus{{Name: "<b>x</b>", Health: "GOOD"}}}
	out := renderWidget(s, nil)
	if strings.Contains(out, "<script>") || strings.Contains(out, "<b>x</b>") {
		t.Fatal("unescaped HTML")
	}
}

func TestResolveSNMPTargetIPAddress(t *testing.T) {
	got, err := resolveSNMPTarget("192.168.20.10", time.Second)
	if err != nil {
		t.Fatal(err)
	}

	if got != "192.168.20.10" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveSNMPTargetNormalHostname(t *testing.T) {
	got, err := resolveSNMPTarget("nas.example.com", time.Second)
	if err != nil {
		t.Fatal(err)
	}

	if got != "nas.example.com" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveSNMPTargetTrimsWhitespace(t *testing.T) {
	got, err := resolveSNMPTarget("  192.168.20.10  ", time.Second)
	if err != nil {
		t.Fatal(err)
	}

	if got != "192.168.20.10" {
		t.Fatalf("got %q", got)
	}
}

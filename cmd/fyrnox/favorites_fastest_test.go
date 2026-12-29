package main

import (
	"fmt"
	"testing"
)

func TestToggleFavorite_AddRemoveDedupAndCap(t *testing.T) {
	e := &VpnEngine{settings: defaultSettings()}

	favs, err := e.ToggleFavorite("muc139.m1.fastly-masque.net", true)
	if err != nil || len(favs) != 1 || favs[0] != "muc139.m1.fastly-masque.net" {
		t.Fatalf("add failed: favs=%v err=%v", favs, err)
	}

	// Duplicate add is a no-op
	favs, err = e.ToggleFavorite("muc139.m1.fastly-masque.net", true)
	if err != nil || len(favs) != 1 {
		t.Fatalf("dedup failed: favs=%v err=%v", favs, err)
	}

	// Empty hostname rejected
	if _, err := e.ToggleFavorite("   ", true); err == nil {
		t.Fatal("expected error for empty hostname")
	}

	// Remove
	favs, err = e.ToggleFavorite("muc139.m1.fastly-masque.net", false)
	if err != nil || len(favs) != 0 {
		t.Fatalf("remove failed: favs=%v err=%v", favs, err)
	}

	// Cap at 50
	for i := 0; i < 60; i++ {
		_, _ = e.ToggleFavorite(fmt.Sprintf("s%d.m1.fastly-masque.net", i), true)
	}
	if got := len(e.GetSettings().FavoriteServers); got != maxFavoriteServers {
		t.Fatalf("favorite cap = %d, want %d", got, maxFavoriteServers)
	}
}

func TestRecordRecentServer_MRUAndCap(t *testing.T) {
	e := &VpnEngine{settings: defaultSettings()}
	for i := 1; i <= 7; i++ {
		e.recordRecentServer(fmt.Sprintf("srv%d.example", i))
	}
	rec := e.GetSettings().RecentServers
	if len(rec) != maxRecentServers {
		t.Fatalf("len(RecentServers) = %d, want %d", len(rec), maxRecentServers)
	}
	if rec[0] != "srv7.example" {
		t.Fatalf("rec[0] = %q, want srv7.example", rec[0])
	}
	e.recordRecentServer("srv4.example")
	rec = e.GetSettings().RecentServers
	if rec[0] != "srv4.example" || len(rec) != maxRecentServers {
		t.Fatalf("MRU promote failed: %v", rec)
	}
}

func TestPickFastestServer_EdgeCases(t *testing.T) {
	// All failed / unmeasured -> nil
	none := pickFastestServer([]ServerLocation{
		{Hostname: "a", PingMs: -1},
		{Hostname: "b", PingMs: 0},
	})
	if none != nil {
		t.Fatalf("expected nil when all servers failed/unmeasured, got %+v", none)
	}

	// Tie picks first healthy deterministically
	tie := pickFastestServer([]ServerLocation{
		{Hostname: "timeout", PingMs: -1},
		{Hostname: "first-fast", PingMs: 48},
		{Hostname: "second-fast", PingMs: 48},
		{Hostname: "slow", PingMs: 120},
	})
	if tie == nil || tie.Hostname != "first-fast" {
		t.Fatalf("expected first-fast, got %+v", tie)
	}
}

func TestSelectFastestServer_CachedWhileConnected(t *testing.T) {
	e := &VpnEngine{
		state:    StateConnected,
		settings: defaultSettings(),
		servers: []ServerLocation{
			{Hostname: "slow.example", CountryCode: "US", PingMs: 180},
			{Hostname: "fast.example", CountryCode: "DE", PingMs: 55},
			{Hostname: "dead.example", CountryCode: "JP", PingMs: -1},
		},
	}
	e.selected = &e.servers[0]
	best := pickFastestServer(e.GetServers())
	if best == nil || best.Hostname != "fast.example" {
		t.Fatalf("expected cached fast.example, got %+v", best)
	}
}

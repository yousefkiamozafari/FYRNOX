package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageHistoryStore_RollupsAndRetention(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage_history.json")
	store := NewUsageHistoryStore(path)

	day1 := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	store.RecordDeltaAt(1000, 200, day1)
	store.RecordDeltaAt(500, 100, day2)
	// Negative deltas must be ignored
	store.RecordDeltaAt(-50, -20, day2)

	sum := store.SummaryAt(day2)
	if sum.TodayDown != 500 || sum.TodayUp != 100 {
		t.Fatalf("today mismatch: down=%d up=%d", sum.TodayDown, sum.TodayUp)
	}
	if sum.MonthDown != 1500 || sum.MonthUp != 300 {
		t.Fatalf("month mismatch: down=%d up=%d", sum.MonthDown, sum.MonthUp)
	}

	// Reload from disk confirms atomic persistence
	reloaded := NewUsageHistoryStore(path)
	sum2 := reloaded.SummaryAt(day2)
	if sum2.MonthDown != 1500 || sum2.MonthUp != 300 {
		t.Fatalf("reloaded month mismatch: down=%d up=%d", sum2.MonthDown, sum2.MonthUp)
	}
}

func TestUsageHistoryStore_SessionCapAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage_history.json")
	store := NewUsageHistoryStore(path)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	store.RecordDeltaAt(4096, 1024, now)

	for i := 1; i <= 60; i++ {
		store.RecordSession(SessionRecord{
			ID:          fmt.Sprintf("s-%d", i),
			ServerHost:  fmt.Sprintf("srv%d.example", i),
			ServerName:  "Germany • Munich",
			CountryCode: "DE",
			RoutingMode: "Wintun TUN",
			StartedAt:   now.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339),
			EndedAt:     now.Format(time.RFC3339),
			DurationSec: 60,
			BytesDown:   100,
			BytesUp:     50,
			EndStatus:   "disconnected",
		})
	}

	sum := store.SummaryAt(now)
	if len(sum.Sessions) != maxSessionHistory {
		t.Fatalf("sessions len = %d, want %d", len(sum.Sessions), maxSessionHistory)
	}
	if sum.Sessions[0].ID != "s-60" {
		t.Fatalf("newest session should be s-60, got %s", sum.Sessions[0].ID)
	}

	// ClearSessions empties sessions but preserves daily/monthly byte totals
	store.ClearSessions()
	after := store.SummaryAt(now)
	if len(after.Sessions) != 0 {
		t.Fatalf("expected 0 sessions after clear, got %d", len(after.Sessions))
	}
	if after.MonthDown != 4096 || after.MonthUp != 1024 {
		t.Fatalf("daily/monthly totals must survive ClearSessions, got down=%d up=%d", after.MonthDown, after.MonthUp)
	}
}

func TestUsageHistoryStore_CorruptedFileRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage_history.json")
	if err := os.WriteFile(path, []byte("{corrupt json!!!"), 0644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	store := NewUsageHistoryStore(path)
	sum := store.Summary()
	if sum.TodayDown != 0 || sum.TodayUp != 0 || len(sum.Sessions) != 0 {
		t.Fatalf("expected clean fallback on corrupted JSON, got %+v", sum)
	}
}

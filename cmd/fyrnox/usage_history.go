package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	maxDailyBuckets   = 90
	maxSessionHistory = 50
)

type DailyUsage struct {
	Date      string `json:"date"` // YYYY-MM-DD (UTC)
	BytesDown int64  `json:"bytes_down"`
	BytesUp   int64  `json:"bytes_up"`
}

type SessionRecord struct {
	ID          string `json:"id"`
	ServerName  string `json:"server_name"`
	ServerHost  string `json:"server_host"`
	CountryCode string `json:"country_code"`
	RoutingMode string `json:"routing_mode"` // "System Proxy" | "Wintun TUN"
	StartedAt   string `json:"started_at"`   // RFC3339
	EndedAt     string `json:"ended_at"`     // RFC3339
	DurationSec int64  `json:"duration_sec"`
	BytesDown   int64  `json:"bytes_down"`
	BytesUp     int64  `json:"bytes_up"`
	EndStatus   string `json:"end_status"` // "disconnected" | "switched" | "error"
}

type UsageHistorySummary struct {
	Daily     []DailyUsage    `json:"daily"`
	Sessions  []SessionRecord `json:"sessions"`
	TodayDown int64           `json:"today_down"`
	TodayUp   int64           `json:"today_up"`
	MonthDown int64           `json:"month_down"`
	MonthUp   int64           `json:"month_up"`
}

type usageHistoryFile struct {
	Daily    []DailyUsage    `json:"daily"`
	Sessions []SessionRecord `json:"sessions"`
}

type UsageHistoryStore struct {
	mu       sync.Mutex
	filePath string
	data     usageHistoryFile
}

func NewUsageHistoryStore(customPath string) *UsageHistoryStore {
	p := customPath
	if p == "" {
		p = filepath.Join(getAppDataDir(), "usage_history.json")
	}
	s := &UsageHistoryStore{filePath: p}
	s.load()
	return s
}

func (s *UsageHistoryStore) load() {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		s.data = usageHistoryFile{}
		return
	}
	var parsed usageHistoryFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		s.data = usageHistoryFile{}
		return
	}
	if len(parsed.Sessions) > maxSessionHistory {
		parsed.Sessions = parsed.Sessions[:maxSessionHistory]
	}
	s.data = parsed
}

func (s *UsageHistoryStore) saveLocked() {
	_ = os.MkdirAll(filepath.Dir(s.filePath), 0755)
	payload, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, payload, 0644); err != nil {
		return
	}
	_ = os.Rename(tmp, s.filePath)
}

func (s *UsageHistoryStore) RecordDelta(downDelta, upDelta int64) {
	s.RecordDeltaAt(downDelta, upDelta, time.Now().UTC())
}

func (s *UsageHistoryStore) RecordDeltaAt(downDelta, upDelta int64, now time.Time) {
	if downDelta < 0 {
		downDelta = 0
	}
	if upDelta < 0 {
		upDelta = 0
	}
	if downDelta == 0 && upDelta == 0 {
		return
	}
	dateKey := now.UTC().Format("2006-01-02")

	s.mu.Lock()
	defer s.mu.Unlock()

	found := false
	for i := range s.data.Daily {
		if s.data.Daily[i].Date == dateKey {
			s.data.Daily[i].BytesDown += downDelta
			s.data.Daily[i].BytesUp += upDelta
			found = true
			break
		}
	}
	if !found {
		s.data.Daily = append(s.data.Daily, DailyUsage{
			Date:      dateKey,
			BytesDown: downDelta,
			BytesUp:   upDelta,
		})
	}
	sort.Slice(s.data.Daily, func(i, j int) bool {
		return s.data.Daily[i].Date < s.data.Daily[j].Date
	})
	if len(s.data.Daily) > maxDailyBuckets {
		s.data.Daily = s.data.Daily[len(s.data.Daily)-maxDailyBuckets:]
	}
	s.saveLocked()
}

func (s *UsageHistoryStore) RecordSession(rec SessionRecord) {
	if rec.BytesDown < 0 {
		rec.BytesDown = 0
	}
	if rec.BytesUp < 0 {
		rec.BytesUp = 0
	}
	if rec.DurationSec < 0 {
		rec.DurationSec = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	next := make([]SessionRecord, 0, maxSessionHistory)
	next = append(next, rec)
	for _, old := range s.data.Sessions {
		if len(next) >= maxSessionHistory {
			break
		}
		next = append(next, old)
	}
	s.data.Sessions = next
	s.saveLocked()
}

func (s *UsageHistoryStore) ClearSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Sessions = nil
	s.saveLocked()
}

func (s *UsageHistoryStore) Summary() UsageHistorySummary {
	return s.SummaryAt(time.Now().UTC())
}

func (s *UsageHistoryStore) SummaryAt(now time.Time) UsageHistorySummary {
	todayKey := now.UTC().Format("2006-01-02")
	monthPrefix := now.UTC().Format("2006-01")

	s.mu.Lock()
	defer s.mu.Unlock()

	dailyCopy := make([]DailyUsage, len(s.data.Daily))
	copy(dailyCopy, s.data.Daily)
	sessCopy := make([]SessionRecord, len(s.data.Sessions))
	copy(sessCopy, s.data.Sessions)

	var todayDown, todayUp, monthDown, monthUp int64
	for _, d := range dailyCopy {
		if d.Date == todayKey {
			todayDown += d.BytesDown
			todayUp += d.BytesUp
		}
		if len(d.Date) >= 7 && d.Date[:7] == monthPrefix {
			monthDown += d.BytesDown
			monthUp += d.BytesUp
		}
	}

	return UsageHistorySummary{
		Daily:     dailyCopy,
		Sessions:  sessCopy,
		TodayDown: todayDown,
		TodayUp:   todayUp,
		MonthDown: monthDown,
		MonthUp:   monthUp,
	}
}

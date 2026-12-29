package main

import (
	"fmt"
	"strings"
)

const (
	maxFavoriteServers = 50
	maxRecentServers   = 5
)

type trayMenuModel struct {
	ShowHideLabel string
	ConnectLabel  string
	QuickSwitch   []ServerLocation
}

func shouldMinimizeOnClose(minimizeToTray, trayInstalled, forceExit bool) bool {
	return minimizeToTray && trayInstalled && !forceExit
}

func mergeQuickSwitchServers(favorites, recents []string, all []ServerLocation, limit int) []ServerLocation {
	if limit <= 0 {
		limit = maxRecentServers
	}
	byHost := make(map[string]ServerLocation, len(all))
	for _, s := range all {
		if s.Hostname != "" {
			byHost[strings.ToLower(s.Hostname)] = s
		}
	}

	seen := make(map[string]bool, limit)
	out := make([]ServerLocation, 0, limit)
	appendList := func(list []string) {
		for _, h := range list {
			if len(out) >= limit {
				return
			}
			key := strings.ToLower(strings.TrimSpace(h))
			if key == "" || seen[key] {
				continue
			}
			srv, ok := byHost[key]
			if !ok {
				continue
			}
			seen[key] = true
			out = append(out, srv)
		}
	}
	appendList(favorites)
	appendList(recents)
	return out
}

func buildTrayMenuModel(state VpnState, activeHost string, windowVisible bool, quickSwitch []ServerLocation) trayMenuModel {
	showHide := "Show FYRNOX"
	if windowVisible {
		showHide = "Hide Window"
	}

	var connLabel string
	switch state {
	case StateConnected:
		connLabel = "Disconnect"
	case StateConnecting, StateReconnecting:
		connLabel = "Connecting..."
	case StateDisconnecting:
		connLabel = "Disconnecting..."
	default:
		connLabel = "Connect Now"
	}

	_ = activeHost
	return trayMenuModel{
		ShowHideLabel: showHide,
		ConnectLabel:  connLabel,
		QuickSwitch:   quickSwitch,
	}
}

func formatQuickSwitchLabel(s ServerLocation, activeHost string) string {
	loc := s.CountryName
	if s.CityName != "" && !strings.EqualFold(s.CityName, s.CountryName) {
		loc = fmt.Sprintf("%s — %s", s.CountryName, s.CityName)
	}
	if s.PingMs > 0 {
		loc = fmt.Sprintf("%s (%d ms)", loc, s.PingMs)
	}
	if strings.EqualFold(s.Hostname, activeHost) {
		return "● " + loc
	}
	return loc
}

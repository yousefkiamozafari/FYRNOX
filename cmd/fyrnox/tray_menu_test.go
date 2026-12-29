package main

import (
	"reflect"
	"testing"
)

func TestShouldMinimizeOnClose(t *testing.T) {
	if shouldMinimizeOnClose(false, true, false) {
		t.Error("expected false when minimizeToTray is disabled")
	}
	if shouldMinimizeOnClose(true, false, false) {
		t.Error("expected false when tray icon is not installed")
	}
	if shouldMinimizeOnClose(true, true, true) {
		t.Error("expected false when forceExit is true")
	}
	if !shouldMinimizeOnClose(true, true, false) {
		t.Error("expected true when minimizeToTray && trayInstalled && !forceExit")
	}
}

func TestMergeQuickSwitchServers(t *testing.T) {
	servers := []ServerLocation{
		{Hostname: "fav1.example", CountryName: "Germany", CityName: "Munich"},
		{Hostname: "fav2.example", CountryName: "Japan", CityName: "Tokyo"},
		{Hostname: "rec1.example", CountryName: "France", CityName: "Paris"},
		{Hostname: "rec2.example", CountryName: "Sweden", CityName: "Stockholm"},
		{Hostname: "rec3.example", CountryName: "Canada", CityName: "Toronto"},
		{Hostname: "rec4.example", CountryName: "Italy", CityName: "Milan"},
	}
	got := mergeQuickSwitchServers(
		[]string{"fav1.example", "fav2.example", "missing.example"},
		[]string{"fav2.example", "rec1.example", "rec2.example", "rec3.example", "rec4.example"},
		servers,
		5,
	)
	var hosts []string
	for _, s := range got {
		hosts = append(hosts, s.Hostname)
	}
	want := []string{"fav1.example", "fav2.example", "rec1.example", "rec2.example", "rec3.example"}
	if !reflect.DeepEqual(hosts, want) {
		t.Fatalf("mergeQuickSwitchServers = %v, want %v", hosts, want)
	}
}

func TestBuildTrayMenuModel(t *testing.T) {
	model := buildTrayMenuModel(StateConnected, "muc139.m1.fastly-masque.net", false, []ServerLocation{
		{Hostname: "muc139.m1.fastly-masque.net", CountryName: "Germany", CityName: "Munich"},
	})
	if model.ShowHideLabel != "Show FYRNOX" {
		t.Errorf("ShowHideLabel = %q, want Show FYRNOX", model.ShowHideLabel)
	}
	if model.ConnectLabel != "Disconnect" {
		t.Errorf("ConnectLabel = %q, want Disconnect", model.ConnectLabel)
	}
	if len(model.QuickSwitch) != 1 {
		t.Errorf("QuickSwitch len = %d, want 1", len(model.QuickSwitch))
	}
}

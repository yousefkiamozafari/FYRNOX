//go:build windows

package main

import (
	"errors"
	"net"
	"testing"

	"golang.org/x/sys/windows"
)

type flagRecordingWfpEngine struct {
	mockWfpEngine
	lastSessionFlags uint32
}

func (f *flagRecordingWfpEngine) Open(serverName *uint16, authnService uint32, authIdentity uintptr, session *FwpmSession0) (uintptr, error) {
	if session != nil {
		f.lastSessionFlags = session.Flags
	}
	return f.mockWfpEngine.Open(serverName, authnService, authIdentity, session)
}

func TestKillSwitch_ModeGuardAndDefault(t *testing.T) {
	s := defaultSettings()
	if s.KillSwitch {
		t.Fatalf("defaultSettings().KillSwitch = true, want false (opt-in)")
	}
	if canEnableKillSwitch(true, false) {
		t.Fatal("Kill Switch must NOT be allowed in System Proxy mode")
	}
	if canEnableKillSwitch(false, true) {
		t.Fatal("Kill Switch must NOT be allowed when setting is disabled")
	}
	if !canEnableKillSwitch(true, true) {
		t.Fatal("Kill Switch should be allowed when enabled AND in Wintun TUN mode")
	}
}

func TestWfpKillSwitch_V4LayerValidation(t *testing.T) {
	for _, c := range []windows.GUID{ConditionFlags, ConditionInterfaceIndex, ConditionIPRemoteAddress, ConditionIPRemotePort, ConditionIPProtocol} {
		if err := ValidateFilterCondition(LayerALEAuthConnectV4, c); err != nil {
			t.Errorf("ALE V4 rejected valid condition %v: %v", c, err)
		}
		if err := ValidateFilterCondition(LayerOutboundTransportV4, c); err != nil {
			t.Errorf("Transport V4 rejected valid condition %v: %v", c, err)
		}
	}
	for _, c := range []windows.GUID{ConditionFlags, ConditionInterfaceIndex, ConditionIPRemoteAddress} {
		if err := ValidateFilterCondition(LayerOutboundIPPacketV4, c); err != nil {
			t.Errorf("IPPacket V4 rejected valid condition %v: %v", c, err)
		}
	}
	if err := ValidateFilterCondition(LayerOutboundIPPacketV4, ConditionIPRemotePort); !errors.Is(err, ErrUnsupportedLayerCondition) {
		t.Errorf("IPPacket V4 must reject ConditionIPRemotePort, got %v", err)
	}
	if err := ValidateFilterCondition(LayerOutboundIPPacketV4, ConditionIPProtocol); !errors.Is(err, ErrUnsupportedLayerCondition) {
		t.Errorf("IPPacket V4 must reject ConditionIPProtocol, got %v", err)
	}
	if fwpV4AddrMask != 0x100 || fwpV6AddrMask != 0x101 {
		t.Errorf("unexpected FWP addr mask enum values: v4=%d v6=%d (want 256, 257)", fwpV4AddrMask, fwpV6AddrMask)
	}
}

func TestWfpKillSwitch_DynamicSessionAndTeardown(t *testing.T) {
	mock := &flagRecordingWfpEngine{}
	wfp := &WfpManager{api: mock}

	if err := wfp.EnableFullKillSwitch(21, net.ParseIP("198.51.100.42"), 2499, true); err != nil {
		t.Fatalf("EnableFullKillSwitch failed: %v", err)
	}
	if mock.lastSessionFlags&fwpmSessionFlagDynamic == 0 {
		t.Fatalf("expected FWPM_SESSION_FLAG_DYNAMIC (0x1), got flags 0x%x", mock.lastSessionFlags)
	}
	if !wfp.IsActive() || !wfp.IsKillSwitchMode() {
		t.Fatalf("expected active kill switch mode, got active=%v ks=%v", wfp.IsActive(), wfp.IsKillSwitchMode())
	}
	if !mock.txCommitted || mock.txAborted {
		t.Fatalf("expected committed tx without abort, got commit=%v abort=%v", mock.txCommitted, mock.txAborted)
	}
	// Verify both V4 and V6 default-deny block filters exist
	var hasV4Block, hasV6Block bool
	for _, f := range mock.filters {
		if f.LayerKey == LayerOutboundIPPacketV4 && f.Action == fwpActionBlock && f.Weight == 10 {
			hasV4Block = true
		}
		if f.LayerKey == LayerOutboundIPPacketV6 && f.Action == fwpActionBlock && f.Weight == 10 {
			hasV6Block = true
		}
	}
	if !hasV4Block || !hasV6Block {
		t.Fatalf("missing default-deny block filters: v4=%v v6=%v", hasV4Block, hasV6Block)
	}

	if err := wfp.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if wfp.IsActive() || wfp.IsKillSwitchMode() || wfp.FilterCount() != 0 {
		t.Fatalf("expected clean state after Close, got active=%v ks=%v count=%d", wfp.IsActive(), wfp.IsKillSwitchMode(), wfp.FilterCount())
	}
}

func TestWfpKillSwitch_AbortOnPartialFailure(t *testing.T) {
	mock := &flagRecordingWfpEngine{}
	mock.failOnFilter = 4
	wfp := &WfpManager{api: mock}

	if err := wfp.EnableFullKillSwitch(21, net.ParseIP("198.51.100.42"), 2499, true); err == nil {
		t.Fatal("expected error on simulated AddFilter failure")
	}
	if !mock.txAborted || mock.txCommitted || !mock.closeCalled {
		t.Fatalf("expected abort+close without commit, got abort=%v commit=%v close=%v", mock.txAborted, mock.txCommitted, mock.closeCalled)
	}
	if wfp.IsActive() || wfp.FilterCount() != 0 {
		t.Fatalf("expected inactive state after failure, got active=%v count=%d", wfp.IsActive(), wfp.FilterCount())
	}
}

func TestWfpKillSwitch_InvalidIfIndexRejected(t *testing.T) {
	mock := &flagRecordingWfpEngine{}
	wfp := &WfpManager{api: mock}

	if err := wfp.EnableFullKillSwitch(0, nil, 0, true); err == nil {
		t.Fatal("expected error when tunIfIndex == 0")
	}
	if mock.openCalled {
		t.Fatal("must not open WFP engine for invalid tunIfIndex")
	}
}

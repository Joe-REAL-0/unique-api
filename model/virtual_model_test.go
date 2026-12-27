package model

import (
	"context"
	"testing"
	"time"
)

func TestVirtualModelIdleWindow(t *testing.T) {
	route := VirtualModelRoute{
		Candidates: []VirtualModelCandidate{{Model: "first"}, {Model: "second"}},
		session:    &virtualSession{},
	}
	probes := 0
	probe := func(context.Context, []VirtualModelCandidate) []ProbeResult {
		probes++
		return []ProbeResult{NewProbeResult(""), NewProbeResult("")}
	}
	request := func(failFirst bool) string {
		var selected string
		route.TryCandidates(context.Background(), probe, func(c VirtualModelCandidate) (string, bool) {
			selected = c.Model
			if failFirst && selected == "first" {
				return "relay failed", false
			}
			return "", true
		})
		return selected
	}
	if got := request(true); got != "second" {
		t.Fatalf("after failure got %q, want second", got)
	}
	for i := 0; i < 2; i++ {
		route.session.lastRequest = route.session.lastRequest.Add(-40 * time.Minute)
		if got := request(false); got != "second" || probes != 1 {
			t.Fatalf("within sliding window got %q, probes %d", got, probes)
		}
	}
	route.session.lastRequest = route.session.lastRequest.Add(-time.Hour)
	if got := request(false); got != "first" || probes != 2 {
		t.Fatalf("after idle hour got %q, probes %d", got, probes)
	}
}

func TestVirtualModelLateFailure(t *testing.T) {
	route := VirtualModelRoute{
		Candidates: []VirtualModelCandidate{{Model: "only"}},
		session:    &virtualSession{},
	}
	ctx := context.Background()
	probes := 0
	probe := func(context.Context, []VirtualModelCandidate) []ProbeResult {
		probes++
		return []ProbeResult{NewProbeResult("")}
	}
	// A second request exhausts and refreshes the pool before the first returns.
	attempts := 0
	route.TryCandidates(ctx, probe, func(VirtualModelCandidate) (string, bool) {
		route.TryCandidates(ctx, probe, func(VirtualModelCandidate) (string, bool) {
			attempts++
			if attempts == 2 {
				return "", true
			}
			return "failed", false
		})
		return "late failure", true
	})
	if !route.TryCandidates(ctx, probe, func(VirtualModelCandidate) (string, bool) { return "", true }) || probes != 2 || attempts != 2 {
		t.Fatalf("late failure invalidated refreshed pool: probes %d, attempts %d", probes, attempts)
	}
	if got := VirtualRuntimeSnapshot([]VirtualModelRoute{route})[route.Name][0]; got.Evicted || !got.Active {
		t.Fatalf("late failure contaminated refreshed state: %+v", got)
	}
}

func TestVirtualRuntimeHistory(t *testing.T) {
	route := VirtualModelRoute{
		Name:       "route",
		Candidates: []VirtualModelCandidate{{Model: "first"}, {Model: "second"}, {Model: "third"}},
		session:    &virtualSession{},
	}
	snapshot := func() []VirtualCandidateRuntime {
		return VirtualRuntimeSnapshot([]VirtualModelRoute{route})[route.Name]
	}
	if got := snapshot(); len(got) != 3 || got[1].Model != "second" || got[1].LastProbeTime != 0 || got[1].Active {
		t.Fatalf("unexpected initial state: %+v", got)
	}
	route.TryCandidates(context.Background(), func(context.Context, []VirtualModelCandidate) []ProbeResult {
		return []ProbeResult{NewProbeResult(""), NewProbeResult("channel disabled"), NewProbeResult("")}
	}, func(c VirtualModelCandidate) (string, bool) {
		if c.Model == "first" {
			return "relay failed", false
		}
		return "", true
	})
	got := snapshot()
	if !got[0].Success || got[0].Active || !got[0].Evicted || got[0].EvictionReason != "relay failed" || got[0].LastProbeTime == 0 {
		t.Fatalf("missing eviction: %+v", got)
	}
	if got[1].Active || got[1].Evicted || got[1].Success || got[1].Reason != "channel disabled" || !got[2].Active {
		t.Fatalf("incorrect state: %+v", got)
	}
	lastRequest := route.session.lastRequest
	route.RecordManualProbes(0, []ProbeResult{NewProbeResult("")})
	route.RecordManualProbes(2, []ProbeResult{NewProbeResult("ping failed")})
	got = snapshot()
	if got[0].Active || !got[0].Evicted || got[2].Success || !got[2].Active || got[2].Reason != "ping failed" || lastRequest != route.session.lastRequest {
		t.Fatalf("manual probe altered pool: %+v", got)
	}
	route.session.lastRequest = lastRequest.Add(-virtualModelSessionTTL)
	if expired := snapshot(); expired[2].Active || expired[0].Evicted || expired[2].Reason != "ping failed" {
		t.Fatalf("incorrect expired state: %+v", expired)
	}
}

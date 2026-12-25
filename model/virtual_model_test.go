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
	probe := func(context.Context, []VirtualModelCandidate) []bool {
		probes++
		return []bool{true, true}
	}
	request := func(failFirst bool) string {
		var selected string
		route.TryCandidates(context.Background(), probe, func(c VirtualModelCandidate) (bool, bool) {
			selected = c.Model
			ok := !failFirst || selected != "first"
			return ok, ok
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
	probe := func(context.Context, []VirtualModelCandidate) []bool {
		probes++
		return []bool{true}
	}
	// A second request exhausts and refreshes the pool before the first returns.
	attempts := 0
	route.TryCandidates(ctx, probe, func(VirtualModelCandidate) (bool, bool) {
		route.TryCandidates(ctx, probe, func(VirtualModelCandidate) (bool, bool) {
			attempts++
			return attempts == 2, attempts == 2
		})
		return false, true
	})
	if !route.TryCandidates(ctx, probe, func(VirtualModelCandidate) (bool, bool) { return true, true }) || probes != 2 || attempts != 2 {
		t.Fatalf("late failure invalidated refreshed pool: probes %d, attempts %d", probes, attempts)
	}
}

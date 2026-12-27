package model

import "time"

// ProbeResult contains only public diagnostics. Keep full precision internally
// so an older check in a slow batch cannot replace a newer manual result.
type ProbeResult struct {
	LastProbeTime int64  `json:"last_probe_time"`
	Success       bool   `json:"success"`
	Reason        string `json:"reason"`
	completed     time.Time
}

func NewProbeResult(reason string) ProbeResult {
	now := time.Now()
	return ProbeResult{LastProbeTime: now.Unix(), Success: reason == "", Reason: reason, completed: now}
}

type VirtualCandidateRuntime struct {
	VirtualModelCandidate
	ProbeResult
	Active         bool   `json:"active"`
	Evicted        bool   `json:"evicted"`
	EvictionReason string `json:"eviction_reason"`
}

// Caller holds s.mu. The result order matches the route's immutable candidates.
func (s *virtualSession) recordProbes(start int, results []ProbeResult, count int) {
	if s.lastProbes == nil {
		s.lastProbes = make([]ProbeResult, count)
	}
	for i, result := range results {
		previous := &s.lastProbes[start+i]
		if !result.completed.Before(previous.completed) {
			*previous = result
		}
	}
}

// RecordManualProbes updates diagnostics only. It never refreshes the pool,
// reinstates an evicted candidate or extends the idle window.
func (route *VirtualModelRoute) RecordManualProbes(start int, results []ProbeResult) []VirtualCandidateRuntime {
	s := route.session
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordProbes(start, results, len(route.Candidates))
	return route.snapshot(start, results)
}

// Caller holds the session lock. Manual probes report their own results even
// if a more recent probe won the race to update the session's history.
func (route *VirtualModelRoute) snapshot(start int, results []ProbeResult) []VirtualCandidateRuntime {
	s := route.session
	live := s != nil && s.pool != nil && time.Since(s.lastRequest) < virtualModelSessionTTL
	count := len(results)
	if results == nil {
		count = len(route.Candidates)
	}
	out := make([]VirtualCandidateRuntime, count)
	for i := range out {
		index := start + i
		out[i].VirtualModelCandidate = route.Candidates[index]
		if results != nil {
			out[i].ProbeResult = results[i]
		}
		if live {
			out[i].Active = s.pool.available[index]
			out[i].EvictionReason = s.pool.evictions[index]
			out[i].Evicted = out[i].EvictionReason != ""
		}
	}
	return out
}

func VirtualRuntimeSnapshot(routes []VirtualModelRoute) map[string][]VirtualCandidateRuntime {
	out := make(map[string][]VirtualCandidateRuntime, len(routes))
	for i := range routes {
		route := &routes[i]
		if s := route.session; s != nil {
			s.mu.Lock()
			out[route.Name] = route.snapshot(0, s.lastProbes)
			s.mu.Unlock()
		} else {
			out[route.Name] = route.snapshot(0, nil)
		}
	}
	return out
}

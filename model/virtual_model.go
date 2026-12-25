package model

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/songquanpeng/one-api/common/config"
)

const VirtualModelsOptionKey = "VirtualModels"
const virtualModelSessionTTL = time.Hour

type VirtualModelCandidate struct {
	ChannelID int    `json:"channel_id"`
	Model     string `json:"model"`
}

type VirtualModelRoute struct {
	Name       string                  `json:"name"`
	Candidates []VirtualModelCandidate `json:"candidates"`
	session    *virtualSession
}

type VirtualModelsConfig struct {
	Routes []VirtualModelRoute `json:"routes"`
}

// Routes are immutable after publication. In-flight requests retain their old
// session when the configuration is replaced, even for a same-name reorder.
var virtualModels = VirtualModelsConfig{Routes: []VirtualModelRoute{}}

func loadVirtualModels(value string) error {
	var next VirtualModelsConfig
	if err := json.Unmarshal([]byte(value), &next); err != nil {
		return err
	}
	for i := range next.Routes {
		next.Routes[i].session = &virtualSession{}
	}
	virtualModels = next
	return nil
}

func GetVirtualModels() VirtualModelsConfig {
	config.OptionMapRWMutex.RLock()
	defer config.OptionMapRWMutex.RUnlock()
	return virtualModels
}

func (candidate VirtualModelCandidate) Channel() (*Channel, error) {
	channel, err := GetChannelById(candidate.ChannelID, true)
	if err != nil {
		return nil, fmt.Errorf("candidate channel %d: %w", candidate.ChannelID, err)
	}
	for _, name := range strings.Split(channel.Models, ",") {
		if strings.TrimSpace(name) == candidate.Model {
			return channel, nil
		}
	}
	return nil, fmt.Errorf("model %q is not registered on channel %d", candidate.Model, candidate.ChannelID)
}

func SaveVirtualModels(config VirtualModelsConfig) error {
	seenNames := make(map[string]bool, len(config.Routes))
	for i := range config.Routes {
		route := &config.Routes[i]
		route.Name = strings.TrimSpace(route.Name)
		if route.Name == "" || strings.Contains(route.Name, ",") || strings.ContainsAny(route.Name, " \t\r\n") {
			return fmt.Errorf("virtual model name %q is invalid", route.Name)
		}
		if seenNames[route.Name] {
			return fmt.Errorf("virtual model %q is duplicated", route.Name)
		}
		seenNames[route.Name] = true
		if len(route.Candidates) == 0 {
			return fmt.Errorf("virtual model %q has no candidates", route.Name)
		}
		seenCandidates := make(map[VirtualModelCandidate]bool, len(route.Candidates))
		for _, candidate := range route.Candidates {
			if candidate.ChannelID <= 0 || strings.TrimSpace(candidate.Model) == "" {
				return fmt.Errorf("virtual model %q has an invalid candidate", route.Name)
			}
			if seenCandidates[candidate] {
				return fmt.Errorf("virtual model %q has a duplicate candidate", route.Name)
			}
			seenCandidates[candidate] = true
			if _, err := candidate.Channel(); err != nil {
				return err
			}
		}
	}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	option := Option{Key: VirtualModelsOptionKey, Value: string(data)}
	if err := DB.Save(&option).Error; err != nil {
		return err
	}
	return updateOptionMap(option.Key, option.Value)
}

func GetVirtualModelRoute(name string) *VirtualModelRoute {
	routes := GetVirtualModels().Routes
	for i := range routes {
		if routes[i].Name == name {
			return &routes[i]
		}
	}
	return nil
}

type virtualSession struct {
	mu          sync.Mutex
	lastRequest time.Time
	pool        *candidatePool
	checking    chan struct{}
}

type candidatePool struct {
	available []bool
}

// A request can use at most two generations: the current pool and a fresh
// one after exhaustion. Late failures only affect their original generation.
func (route *VirtualModelRoute) TryCandidates(ctx context.Context, probe func(context.Context, []VirtualModelCandidate) []bool, try func(VirtualModelCandidate) (success, stop bool)) bool {
	s := route.session
	s.mu.Lock()
	now := time.Now()
	if now.Sub(s.lastRequest) >= virtualModelSessionTTL {
		s.pool = nil
	}
	s.lastRequest = now
	s.mu.Unlock()
	var previous *candidatePool
	for pass := 0; pass < 2; pass++ {
		pool := route.getPool(ctx, previous, probe)
		if pool == nil {
			return true
		}
		for i, candidate := range route.Candidates {
			s.mu.Lock()
			available := pool.available[i]
			s.mu.Unlock()
			if !available {
				continue
			}
			if ctx.Err() != nil {
				return true
			}
			success, stop := try(candidate)
			if ctx.Err() != nil {
				return true
			}
			if !success {
				s.mu.Lock()
				pool.available[i] = false
				s.mu.Unlock()
			}
			if stop {
				return true
			}
		}
		previous = pool
	}
	return false
}

func (route *VirtualModelRoute) getPool(ctx context.Context, previous *candidatePool, probe func(context.Context, []VirtualModelCandidate) []bool) *candidatePool {
	s := route.session
	for ctx.Err() == nil {
		s.mu.Lock()
		if pool := s.pool; pool != nil && pool != previous {
			s.mu.Unlock()
			return pool
		}
		if done := s.checking; done != nil {
			s.mu.Unlock()
			select {
			case <-done:
			case <-ctx.Done():
			}
			continue
		}
		s.checking = make(chan struct{})
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			close(s.checking)
			s.checking = nil
			s.mu.Unlock()
		}()
		pool := &candidatePool{available: probe(ctx, route.Candidates)}
		if ctx.Err() != nil {
			return nil
		}
		s.mu.Lock()
		s.pool = pool
		s.mu.Unlock()
		return pool
	}
	return nil
}

package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/songquanpeng/one-api/common/config"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	Routes  []VirtualModelRoute `json:"routes"`
	Version string              `json:"version,omitempty"`
}

var ErrVirtualModelsConflict = errors.New("virtual model configuration changed")

// Routes are immutable after publication. In-flight requests retain their old
// session when the configuration is replaced, even for a same-name reorder.
var virtualModels = VirtualModelsConfig{Routes: []VirtualModelRoute{}, Version: virtualModelsVersion(nil)}
var virtualModelsSaveMu sync.Mutex

func virtualModelsVersion(routes []VirtualModelRoute) string {
	if routes == nil {
		routes = []VirtualModelRoute{}
	}
	data, _ := json.Marshal(struct {
		Routes []VirtualModelRoute `json:"routes"`
	}{Routes: routes})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func loadVirtualModels(value string) error {
	var next VirtualModelsConfig
	if err := json.Unmarshal([]byte(value), &next); err != nil {
		return err
	}
	for i := range next.Routes {
		next.Routes[i].session = &virtualSession{}
	}
	next.Version = virtualModelsVersion(next.Routes)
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

func SaveVirtualModels(config VirtualModelsConfig, expectedVersion string) (string, error) {
	virtualModelsSaveMu.Lock()
	defer virtualModelsSaveMu.Unlock()
	seenNames := make(map[string]bool, len(config.Routes))
	for i := range config.Routes {
		route := &config.Routes[i]
		route.Name = strings.TrimSpace(route.Name)
		if route.Name == "" || strings.Contains(route.Name, ",") || strings.ContainsAny(route.Name, " \t\r\n") {
			return "", fmt.Errorf("virtual model name %q is invalid", route.Name)
		}
		if seenNames[route.Name] {
			return "", fmt.Errorf("virtual model %q is duplicated", route.Name)
		}
		seenNames[route.Name] = true
		if len(route.Candidates) == 0 {
			return "", fmt.Errorf("virtual model %q has no candidates", route.Name)
		}
		seenCandidates := make(map[VirtualModelCandidate]bool, len(route.Candidates))
		for _, candidate := range route.Candidates {
			if candidate.ChannelID <= 0 || strings.TrimSpace(candidate.Model) == "" {
				return "", fmt.Errorf("virtual model %q has an invalid candidate", route.Name)
			}
			if seenCandidates[candidate] {
				return "", fmt.Errorf("virtual model %q has a duplicate candidate", route.Name)
			}
			seenCandidates[candidate] = true
			if _, err := candidate.Channel(); err != nil {
				return "", err
			}
		}
	}

	data, err := json.Marshal(struct {
		Routes []VirtualModelRoute `json:"routes"`
	}{Routes: config.Routes})
	if err != nil {
		return "", err
	}
	nextVersion := virtualModelsVersion(config.Routes)
	emptyVersion := virtualModelsVersion(nil)
	option := Option{Key: VirtualModelsOptionKey}
	result := DB.Where(&Option{Key: VirtualModelsOptionKey}).First(&option)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		if expectedVersion != emptyVersion {
			return "", ErrVirtualModelsConflict
		}
		if nextVersion == emptyVersion {
			return emptyVersion, nil
		}
		result = DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&Option{Key: VirtualModelsOptionKey, Value: string(data)})
		if result.Error != nil {
			return "", result.Error
		}
		if result.RowsAffected != 1 {
			return "", ErrVirtualModelsConflict
		}
	} else if result.Error != nil {
		return "", result.Error
	} else {
		oldValue := option.Value
		var persisted VirtualModelsConfig
		if err := json.Unmarshal([]byte(oldValue), &persisted); err != nil {
			return "", err
		}
		persistedVersion := virtualModelsVersion(persisted.Routes)
		if expectedVersion != persistedVersion {
			return "", ErrVirtualModelsConflict
		}
		if nextVersion == persistedVersion {
			if GetVirtualModels().Version != persistedVersion {
				if err := updateOptionMap(VirtualModelsOptionKey, oldValue); err != nil {
					return "", err
				}
			}
			return persistedVersion, nil
		}
		result = DB.Model(&Option{}).
			Where(&Option{Key: VirtualModelsOptionKey, Value: oldValue}).
			Update("value", string(data))
		if result.Error != nil {
			return "", result.Error
		}
		if result.RowsAffected != 1 {
			return "", ErrVirtualModelsConflict
		}
	}
	if err := updateOptionMap(VirtualModelsOptionKey, string(data)); err != nil {
		return "", err
	}
	return nextVersion, nil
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
	lastProbes  []ProbeResult
}

type candidatePool struct {
	available []bool
	evictions []string
}

// A request can use at most two generations: the current pool and a fresh
// one after exhaustion. Late failures only affect their original generation.
func (route *VirtualModelRoute) TryCandidates(ctx context.Context, probe func(context.Context, []VirtualModelCandidate) []ProbeResult, try func(VirtualModelCandidate) (evictionReason string, stop bool)) bool {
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
			reason, stop := try(candidate)
			if ctx.Err() != nil {
				return true
			}
			if reason != "" {
				s.mu.Lock()
				pool.available[i] = false
				pool.evictions[i] = reason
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

func (route *VirtualModelRoute) getPool(ctx context.Context, previous *candidatePool, probe func(context.Context, []VirtualModelCandidate) []ProbeResult) *candidatePool {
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
		results := probe(ctx, route.Candidates)
		if ctx.Err() != nil {
			return nil
		}
		pool := &candidatePool{available: make([]bool, len(results)), evictions: make([]string, len(results))}
		for i, result := range results {
			pool.available[i] = result.Success
		}
		s.mu.Lock()
		s.recordProbes(0, results, len(route.Candidates))
		s.pool = pool
		s.mu.Unlock()
		return pool
	}
	return nil
}

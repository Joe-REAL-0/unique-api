// Package channelapi defines the channel fields shared by the CLI and agent API.
package channelapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/songquanpeng/one-api/relay/channeltype"
)

const (
	Enabled  = 1
	Disabled = 2
)

// View is an allowlist. In particular, even URL paths and queries may contain
// credentials. Never forward the full server object to output formatters.
type View struct {
	ID                 int     `json:"id"`
	Name               string  `json:"name"`
	Type               int     `json:"type"`
	Status             int     `json:"status"`
	Group              string  `json:"group"`
	Models             string  `json:"models"`
	ModelMapping       *string `json:"model_mapping"`
	Priority           *int64  `json:"priority"`
	Weight             *uint   `json:"weight"`
	Balance            float64 `json:"balance"`
	BalanceUpdatedTime int64   `json:"balance_updated_time"`
	CreatedTime        int64   `json:"created_time"`
	ResponseTime       int     `json:"response_time"`
	TestTime           int64   `json:"test_time"`
	UsedQuota          int64   `json:"used_quota"`
}

type Write struct {
	ID           int     `json:"id,omitempty"`
	Name         string  `json:"name,omitempty"`
	Type         int     `json:"type,omitempty"`
	Status       int     `json:"status,omitempty"`
	BaseURL      *string `json:"base_url,omitempty"`
	Group        string  `json:"group,omitempty"`
	Models       string  `json:"models,omitempty"`
	ModelMapping *string `json:"model_mapping,omitempty"`
	Priority     *int64  `json:"priority,omitempty"`
	Weight       *uint   `json:"weight,omitempty"`
	Key          string  `json:"key,omitempty"`
}

// Reject duplicate and case-folded names as well as null: a patch is either
// unambiguous or rejected. Decode into a fresh object to avoid partial writes.
func (w *Write) UnmarshalJSON(data []byte) error {
	bad := errors.New("invalid channel object")
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') || !utf8.Valid(data) {
		return bad
	}
	var v Write
	fields := map[string]any{
		"id": &v.ID, "name": &v.Name, "type": &v.Type, "status": &v.Status,
		"base_url": &v.BaseURL, "group": &v.Group, "models": &v.Models,
		"model_mapping": &v.ModelMapping, "priority": &v.Priority, "weight": &v.Weight, "key": &v.Key,
	}
	for d.More() {
		t, err := d.Token()
		name, ok := t.(string)
		if err != nil || !ok || fields[name] == nil {
			return bad
		}
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, fields[name]) != nil {
			return bad
		}
		delete(fields, name)
		switch name {
		case "id":
			if v.ID <= 0 { return bad }
		case "type":
			if v.Type <= channeltype.Unknown || v.Type >= channeltype.Dummy { return bad }
		case "status":
			if v.Status != Enabled && v.Status != Disabled { return bad }
		case "name", "group", "models", "key":
			if bytes.Equal(raw, []byte(`""`)) { return bad }
		}
	}
	if t, err := d.Token(); err != nil || t != json.Delim('}') {
		return bad
	}
	*w = v
	return nil
}

func validList(s string, max int) bool {
	if s == "" { return true }
	if strings.Count(s, ",") >= max { return false }
	seen := make(map[string]bool)
	for _, item := range strings.Split(s, ",") {
		if item == "" || item != strings.TrimSpace(item) || strings.IndexFunc(item, unicode.IsControl) >= 0 || seen[item] {
			return false
		}
		seen[item] = true
	}
	return true
}

func (w Write) Validate(create bool) error {
	if create {
		if w.ID != 0 || w.Status != Disabled || w.Type == 0 || w.Name == "" || w.Models == "" || w.Key == "" {
			return errors.New("create requires name, type, models and key and must be disabled")
		}
		if w.BaseURL != nil && *w.BaseURL != "" {
			u, err := url.Parse(*w.BaseURL)
			if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
				return errors.New("expected an HTTP(S) base_url without credentials, query or fragment")
			}
		}
	} else {
		if w.ID <= 0 || w.Type != 0 || w.BaseURL != nil {
			return errors.New("update requires an ID and cannot change type or base_url")
		}
		if w == (Write{ID: w.ID}) { return errors.New("empty update") }
	}
	if w.Key != strings.TrimSpace(w.Key) || strings.IndexFunc(w.Key, unicode.IsControl) >= 0 {
		return errors.New("expected one nonempty channel key")
	}
	if w.Name != strings.TrimSpace(w.Name) || strings.IndexFunc(w.Name, unicode.IsControl) >= 0 || len(w.Group) > 32 || !validList(w.Group, 16) || !validList(w.Models, 512) {
		return errors.New("invalid name or comma-separated group or models")
	}
	if w.ModelMapping != nil && *w.ModelMapping != "" {
		var mapping map[string]string
		if len(*w.ModelMapping) > 1024 || json.Unmarshal([]byte(*w.ModelMapping), &mapping) != nil || mapping == nil {
			return errors.New("model_mapping must encode a JSON object of model names")
		}
		for from, to := range mapping {
			if from == "" || to == "" || !validList(from, 1) || !validList(to, 1) { return errors.New("invalid model mapping") }
		}
	}
	return nil
}

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/spf13/cobra"
)

type virtualCandidate struct {
	ChannelID int    `json:"channel_id"`
	Model     string `json:"model"`
}
type virtualRoute struct {
	Name       string             `json:"name"`
	Candidates []virtualCandidate `json:"candidates"`
}
type virtualChannel struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Models string `json:"models"`
	Status int    `json:"status"`
}
type candidateRuntime struct {
	virtualCandidate
	LastProbeTime  int64  `json:"last_probe_time"`
	Success        bool   `json:"success"`
	Reason         string `json:"reason"`
	Active         bool   `json:"active"`
	Evicted        bool   `json:"evicted"`
	EvictionReason string `json:"eviction_reason"`
}
type virtualState struct {
	Routes   []virtualRoute                `json:"routes"`
	Channels []virtualChannel              `json:"channels,omitempty"`
	Version  string                        `json:"version"`
	Runtime  map[string][]candidateRuntime `json:"runtime,omitempty"`
}

func (a *app) virtualState() (virtualState, error) {
	var s virtualState
	err := a.call("GET", "/api/virtual-model/", nil, &s)
	if err == nil && s.Routes == nil {
		err = failure(1, "INVALID_RESPONSE", "Missing route list", "Check the gateway version")
	}
	return s, err
}

func findRoute(routes []virtualRoute, name string) (virtualRoute, int) {
	for i, r := range routes {
		if r.Name == name {
			return r, i
		}
	}
	return virtualRoute{}, -1
}

func (a *app) virtual() *cobra.Command {
	root := &cobra.Command{Use: "virtual", Short: "Manage virtual model routes"}
	list := command("list", "List virtual model routes", "read", func(*cobra.Command, []string) (any, error) {
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		return map[string]any{"routes": s.Routes, "count": len(s.Routes)}, nil
	})
	get := command("get <name>", "Show one virtual model route", "read", func(_ *cobra.Command, args []string) (any, error) {
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		r, i := findRoute(s.Routes, args[0])
		if i < 0 {
			return nil, failure(4, "NOT_FOUND", "Virtual route not found", "Use virtual list")
		}
		return r, nil
	})
	get.Args = cobra.ExactArgs(1)
	create := command("create <name>", "Create a virtual model route", "write", func(cmd *cobra.Command, args []string) (any, error) {
		channel, _ := cmd.Flags().GetInt("channel")
		modelName, _ := cmd.Flags().GetString("model")
		if channel <= 0 || strings.TrimSpace(modelName) == "" {
			return nil, invalid("Specify --channel ID and --model NAME")
		}
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		if _, i := findRoute(s.Routes, args[0]); i >= 0 {
			return nil, failure(6, "CONFLICT", "Virtual route already exists", "Choose another route name")
		}
		s.Routes = append(s.Routes, virtualRoute{Name: args[0], Candidates: []virtualCandidate{{ChannelID: channel, Model: modelName}}})
		return a.saveVirtual(s, "create", args[0])
	})
	create.Args = cobra.ExactArgs(1)
	create.Flags().Int("channel", 0, "Channel ID for the first candidate")
	create.Flags().String("model", "", "Model name for the first candidate")
	removeRoute := command("delete <name>", "Delete a virtual model route", "dangerous", func(_ *cobra.Command, args []string) (any, error) {
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		_, i := findRoute(s.Routes, args[0])
		if i < 0 {
			return nil, failure(4, "NOT_FOUND", "Virtual route not found", "Use virtual list")
		}
		s.Routes = append(s.Routes[:i], s.Routes[i+1:]...)
		return a.saveVirtual(s, "delete", args[0])
	})
	removeRoute.Args = cobra.ExactArgs(1)
	add := command("add <name>", "Add a candidate to a virtual route", "write", func(cmd *cobra.Command, args []string) (any, error) {
		channel, _ := cmd.Flags().GetInt("channel")
		modelName, _ := cmd.Flags().GetString("model")
		if channel <= 0 || strings.TrimSpace(modelName) == "" {
			return nil, invalid("Specify --channel ID and --model NAME")
		}
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		r, i := findRoute(s.Routes, args[0])
		if i < 0 {
			return nil, failure(4, "NOT_FOUND", "Virtual route not found", "Use virtual list")
		}
		candidate := virtualCandidate{channel, modelName}
		for _, c := range r.Candidates {
			if c == candidate {
				return nil, failure(6, "CONFLICT", "Candidate already exists", "Choose a different channel and model")
			}
		}
		r.Candidates = append(r.Candidates, candidate)
		s.Routes[i] = r
		return a.saveVirtual(s, "add", args[0])
	})
	add.Args = cobra.ExactArgs(1)
	add.Flags().Int("channel", 0, "Channel ID")
	add.Flags().String("model", "", "Model name")
	remove := command("remove <name>", "Remove a candidate from a virtual route", "write", func(cmd *cobra.Command, args []string) (any, error) {
		channel, _ := cmd.Flags().GetInt("channel")
		modelName, _ := cmd.Flags().GetString("model")
		if channel <= 0 || modelName == "" {
			return nil, invalid("Specify --channel ID and --model NAME")
		}
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		r, i := findRoute(s.Routes, args[0])
		if i < 0 {
			return nil, failure(4, "NOT_FOUND", "Virtual route not found", "Use virtual list")
		}
		found := -1
		for j, c := range r.Candidates {
			if c.ChannelID == channel && c.Model == modelName {
				found = j
				break
			}
		}
		if found < 0 {
			return nil, failure(4, "NOT_FOUND", "Candidate not found", "Use virtual get")
		}
		r.Candidates = append(r.Candidates[:found], r.Candidates[found+1:]...)
		s.Routes[i] = r
		return a.saveVirtual(s, "remove", args[0])
	})
	remove.Args = cobra.ExactArgs(1)
	remove.Flags().Int("channel", 0, "Channel ID")
	remove.Flags().String("model", "", "Model name")
	reorder := command("reorder <name>", "Move a candidate to a position", "write", func(cmd *cobra.Command, args []string) (any, error) {
		channel, _ := cmd.Flags().GetInt("channel")
		modelName, _ := cmd.Flags().GetString("model")
		position, _ := cmd.Flags().GetInt("position")
		if channel <= 0 || modelName == "" || position < 1 {
			return nil, invalid("Specify --channel ID --model NAME and --position N (1-based)")
		}
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		r, i := findRoute(s.Routes, args[0])
		if i < 0 {
			return nil, failure(4, "NOT_FOUND", "Virtual route not found", "Use virtual list")
		}
		from := -1
		for j, c := range r.Candidates {
			if c.ChannelID == channel && c.Model == modelName {
				from = j
				break
			}
		}
		if from < 0 {
			return nil, failure(4, "NOT_FOUND", "Candidate not found", "Use virtual get")
		}
		if position > len(r.Candidates) {
			return nil, invalid("Position exceeds candidate count")
		}
		c := r.Candidates[from]
		r.Candidates = append(r.Candidates[:from], r.Candidates[from+1:]...)
		r.Candidates = append(r.Candidates, virtualCandidate{})
		copy(r.Candidates[position:], r.Candidates[position-1:])
		r.Candidates[position-1] = c
		s.Routes[i] = r
		return a.saveVirtual(s, "reorder", args[0])
	})
	reorder.Args = cobra.ExactArgs(1)
	reorder.Flags().Int("channel", 0, "Channel ID")
	reorder.Flags().String("model", "", "Model name")
	reorder.Flags().Int("position", 0, "Destination position (1-based)")
	inspect := command("inspect [name]", "Inspect static route checks and runtime state", "read", func(_ *cobra.Command, args []string) (any, error) {
		if len(args) == 0 {
			return a.inspectRoutes()
		}
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		r, i := findRoute(s.Routes, args[0])
		if i < 0 {
			return nil, failure(4, "NOT_FOUND", "Virtual route not found", "Use virtual list")
		}
		return map[string]any{"route": r, "runtime": s.Runtime[args[0]], "checks": checkVirtualRoute(r, s.Routes, s.Channels)}, nil
	})
	inspect.Args = cobra.MaximumNArgs(1)

	probe := command("probe <name>", "Probe virtual route candidates", "probe", func(cmd *cobra.Command, args []string) (any, error) {
		body := map[string]any{"name": args[0]}
		if cmd.Flags().Changed("channel") || cmd.Flags().Changed("model") {
			id, _ := cmd.Flags().GetInt("channel")
			name, _ := cmd.Flags().GetString("model")
			if id <= 0 || name == "" {
				return nil, invalid("Specify both --channel and --model")
			}
			body["channel_id"] = id
			body["model"] = name
		}
		var result struct {
			Name       string             `json:"name"`
			Candidates []candidateRuntime `json:"candidates"`
		}
		if err := a.call("POST", "/api/virtual-model/probe", body, &result); err != nil {
			return nil, err
		}
		return result, nil
	})
	probe.Args = cobra.ExactArgs(1)
	probe.Flags().Int("channel", 0, "Probe only this channel candidate")
	probe.Flags().String("model", "", "Probe only this model candidate")
	export := command("export", "Export route configuration", "read", func(_ *cobra.Command, _ []string) (any, error) {
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		data := map[string]any{"version": s.Version, "routes": s.Routes}
		if a.file != "" && a.file != "-" {
			if err := writeVirtualFile(a.file, data); err != nil {
				return nil, failure(1, "FILE_IO", "Cannot write route export", "Check output path and permissions")
			}
		}
		return data, nil
	})
	apply := command("apply", "Replace route configuration from --file", "dangerous", func(_ *cobra.Command, _ []string) (any, error) {
		var input struct {
			Version string         `json:"version"`
			Routes  []virtualRoute `json:"routes"`
		}
		if err := readJSON(a.file, &input); err != nil {
			return nil, err
		}
		if input.Routes == nil || input.Version == "" {
			return nil, invalid("Expected version and routes from virtual export --file PATH")
		}
		s, err := a.virtualState()
		if err != nil {
			return nil, err
		}
		if input.Version != s.Version {
			return nil, failure(6, "STALE_EXPORT", "Exported route version is stale", "Export current routes before applying")
		}
		return a.replaceVirtual(s, input.Routes, "apply")
	})
	list.Example = "uapi virtual list"
	get.Example = "uapi virtual get open-code"
	add.Example = "uapi virtual add open-code --channel 7 --model gpt-4o --dry-run"
	remove.Example = "uapi virtual remove open-code --channel 7 --model gpt-4o --dry-run"
	reorder.Example = "uapi virtual reorder open-code --channel 7 --model gpt-4o --position 1 --dry-run"
	inspect.Example = "uapi virtual inspect open-code"
	probe.Example = "uapi virtual probe open-code --channel 7 --model gpt-4o --allow-cost"
	export.Example = "uapi virtual export --file routes.json"
	create.Example = "uapi virtual create fast --channel 7 --model gpt-4o --dry-run"
	removeRoute.Example = "uapi virtual delete old-route --dry-run\nuapi virtual delete old-route --yes"
	apply.Example = "uapi virtual apply --file routes.json --dry-run\nuapi virtual apply --file routes.json --yes"
	create.MarkFlagRequired("channel")
	create.MarkFlagRequired("model")
	add.MarkFlagRequired("channel")
	add.MarkFlagRequired("model")
	remove.MarkFlagRequired("channel")
	remove.MarkFlagRequired("model")
	reorder.MarkFlagRequired("channel")
	reorder.MarkFlagRequired("model")
	reorder.MarkFlagRequired("position")
	root.AddCommand(list, get, create, removeRoute, add, remove, reorder, inspect, probe, export, apply)
	return root
}
func writeVirtualFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
func (a *app) saveVirtual(state virtualState, action, name string) (any, error) {
	return a.replaceVirtual(state, state.Routes, action+" "+name)
}
func (a *app) replaceVirtual(state virtualState, routes []virtualRoute, action string) (any, error) {
	if state.Version == "" {
		return nil, failure(6, "MISSING_VERSION", "Server does not support versioned writes", "Upgrade Unique API before editing routes")
	}
	for _, r := range routes {
		if strings.ContainsAny(r.Name, ", \t\r\n") {
			return nil, invalid("Invalid route name")
		}
		if issues := routeIssues(r, routes, state.Channels, false); len(issues) > 0 {
			return nil, invalid(issues[0])
		}
	}
	if a.dryRun {
		return map[string]any{"action": action, "routes": routes, "dry_run": true}, nil
	}
	body := map[string]any{"routes": routes}
	if err := a.request("PUT", "/api/virtual-model/", body, nil, map[string]string{"If-Match": "\"" + state.Version + "\""}); err != nil {
		return nil, err
	}
	verify, err := a.virtualState()
	if err != nil {
		return nil, failure(5, "VERIFY_FAILED", "Configuration saved but could not be verified", "Run virtual inspect")
	}
	if !reflect.DeepEqual(verify.Routes, routes) {
		return nil, failure(6, "VERIFY_MISMATCH", "Saved configuration differs from requested routes", "Run virtual inspect")
	}
	return map[string]any{"action": action, "routes": verify.Routes, "version": verify.Version, "verified": true}, nil
}
func (a *app) inspectRoutes() (any, error) {
	s, err := a.virtualState()
	if err != nil {
		return nil, err
	}
	checks := make([]any, 0, len(s.Routes))
	for _, r := range s.Routes {
		checks = append(checks, checkVirtualRoute(r, s.Routes, s.Channels))
	}
	return map[string]any{"routes": s.Routes, "runtime": s.Runtime, "checks": checks, "version": s.Version}, nil
}

type routeCheck struct {
	Name   string   `json:"name"`
	OK     bool     `json:"ok"`
	Issues []string `json:"issues"`
}

func checkVirtualRoute(route virtualRoute, routes []virtualRoute, channels []virtualChannel) routeCheck {
	issues := routeIssues(route, routes, channels, true)
	return routeCheck{route.Name, len(issues) == 0, issues}
}

// A disabled channel is a diagnostic finding but still valid in a saved route.
func routeIssues(route virtualRoute, routes []virtualRoute, channels []virtualChannel, checkStatus bool) []string {
	issues := []string{}
	if strings.TrimSpace(route.Name) == "" {
		issues = append(issues, "empty name")
	}
	if len(route.Candidates) == 0 {
		issues = append(issues, "no candidates")
	}
	seen := map[virtualCandidate]bool{}
	for _, c := range route.Candidates {
		if c.ChannelID <= 0 || strings.TrimSpace(c.Model) == "" {
			issues = append(issues, "invalid candidate")
			continue
		}
		if seen[c] {
			issues = append(issues, "duplicate candidate")
		}
		seen[c] = true
		found := false
		for _, channel := range channels {
			if channel.ID == c.ChannelID {
				found = true
				if checkStatus && channel.Status != 1 {
					issues = append(issues, fmt.Sprintf("channel %d is disabled", c.ChannelID))
				}
				member := false
				for _, model := range strings.Split(channel.Models, ",") {
					if strings.TrimSpace(model) == c.Model {
						member = true
						break
					}
				}
				if !member {
					issues = append(issues, fmt.Sprintf("model %q is not registered on channel %d", c.Model, c.ChannelID))
				}
				break
			}
		}
		if !found {
			issues = append(issues, fmt.Sprintf("channel %d is missing", c.ChannelID))
		}
	}
	duplicates := 0
	for _, r := range routes {
		if r.Name == route.Name {
			duplicates++
		}
	}
	if duplicates > 1 {
		issues = append(issues, "duplicate route name")
	}
	return issues
}

package cli

import (
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/songquanpeng/one-api/internal/channelapi"
	"github.com/spf13/cobra"
)

const channelPath = "/api/channel/"

func (a *app) channel() *cobra.Command {
	group := &cobra.Command{Use: "channel", Short: "Manage upstream channels"}
	list := command("list", "List channels without credentials", "read", a.listChannels)
	list.Flags().String("keyword", "", "search by ID or name prefix")
	list.Example = "uapi channel list --limit 10 --fields id,name,status"
	group.AddCommand(list)

	for _, spec := range []struct{ use, short, risk, example string }{
		{"get ID", "Show channel metadata", "read", "get 1"},
		{"create", "Create one manually disabled channel from JSON", "write", "create --file channel.json --key-env UPSTREAM_KEY --dry-run"},
		{"update ID", "Patch channel fields from JSON (live edits require --yes)", "write", "update 1 --file - --dry-run"},
		{"enable ID", "Enable channel routing", "dangerous", "enable 1 --yes"},
		{"disable ID", "Manually disable channel routing", "dangerous", "disable 1 --yes"},
		{"delete ID", "Delete a channel", "dangerous", "delete 1 --dry-run"},
		{"test ID", "Probe a registered model without changing channel status", "probe", "test 1 --model gpt-4o --allow-cost"},
		{"discover ID", "Discover upstream models without modifying the channel", "probe", "discover 1 --allow-cost"},
		{"balance ID", "Refresh the stored upstream balance", "probe", "balance 1 --allow-cost"},
	} {
		cmd := command(spec.use, spec.short, spec.risk, a.runChannel)
		if cmd.Name() != "create" {
			cmd.Args = cobra.ExactArgs(1)
		}
		switch cmd.Name() {
		case "create", "update":
			cmd.Flags().String("key-env", "", "name of environment variable containing the upstream key (instead of JSON key)")
			cmd.Long = spec.short + `. Supply --file PATH or --file - (stdin).
Create requires name, type, models (comma-separated) and key. base_url is create-only.
Optional fields: group, weight, priority, model_mapping (a JSON-encoded string).
Use enable/disable to change status. Credentials and base_url are never displayed.`
		case "test":
			cmd.Flags().String("model", "", "registered model (default: first configured model)")
		}
		cmd.Example = "uapi channel " + spec.example
		group.AddCommand(cmd)
	}
	return group
}

func (a *app) listChannels(cmd *cobra.Command, _ []string) (any, error) {
	keyword, _ := cmd.Flags().GetString("keyword")
	rows := []channelapi.View{}
	for page := 0; len(rows) < a.limit; page++ {
		path := channelPath + "?p=" + strconv.Itoa(page)
		if keyword != "" {
			path = channelPath + "search?keyword=" + url.QueryEscape(keyword)
		}
		var batch []channelapi.View
		if err := a.call("GET", path, nil, &batch); err != nil {
			return nil, err
		}
		// Pages are ordered by descending ID. A concurrent insertion can
		// shift the last item of one page onto the next.
		count := len(rows)
		for _, ch := range batch {
			if keyword == "" && count > 0 && ch.ID >= rows[count-1].ID {
				continue
			}
			rows = append(rows, ch)
			if len(rows) == a.limit {
				break
			}
		}
		if len(rows) == count {
			break
		}
		if keyword != "" {
			break
		}
	}
	return rows, nil
}

func (a *app) getChannel(id int) (channelapi.View, error) {
	var ch channelapi.View
	err := a.call("GET", channelPath+strconv.Itoa(id), nil, &ch)
	if err == nil && ch.ID != id {
		err = failure(1, "INVALID_RESPONSE", "Expected channel ID was missing or different", "Check the server version")
	}
	return ch, err
}

func (a *app) runChannel(cmd *cobra.Command, args []string) (any, error) {
	action := cmd.Name()
	var id int
	if action != "create" {
		var err error
		id, err = strconv.Atoi(args[0])
		if err != nil || id <= 0 {
			return nil, invalid("Expected a positive channel ID")
		}
	}
	switch action {
	case "get":
		return a.getChannel(id)
	case "test":
		model, _ := cmd.Flags().GetString("model")
		var probe struct {
			ChannelID     int    `json:"channel_id"`
			Model         string `json:"model"`
			LastProbeTime int64  `json:"last_probe_time"`
			Success       bool   `json:"success"`
		}
		if err := a.call("POST", channelPath+"probe/"+args[0], map[string]string{"model": model}, &probe); err != nil {
			return nil, err
		}
		if !probe.Success || probe.ChannelID != id || (model != "" && probe.Model != model) {
			return nil, failure(1, "PROBE_FAILED", "Upstream model probe failed", "Check channel configuration and registered models")
		}
		return probe, nil
	case "discover":
		var data struct {
			Models []string `json:"models"`
		}
		if err := a.call("POST", channelPath+"discover/"+args[0], struct{}{}, &data); err != nil {
			return nil, err
		}
		return data, nil
	case "balance":
		var data struct {
			Balance *float64 `json:"balance"`
		}
		if err := a.call("GET", channelPath+"update_balance/"+args[0], nil, &data); err != nil {
			return nil, err
		}
		if data.Balance == nil {
			return nil, failure(1, "INVALID_RESPONSE", "Channel balance was missing", "Check the server version")
		}
		return data, nil
	}
	return a.changeChannel(cmd, id)
}

var channelEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (a *app) channelInput(cmd *cobra.Command, id int) (channelapi.Write, error) {
	var input channelapi.Write
	if err := readJSON(a.file, &input); err != nil {
		return input, err
	}
	if input.ID != 0 || (id != 0 && input.Status != 0) {
		return input, invalid("Supply the ID as an argument and change status with enable or disable")
	}
	input.ID = id
	if id == 0 && input.Status == 0 {
		input.Status = channelapi.Disabled
	}
	if cmd.Flags().Changed("key-env") {
		name, _ := cmd.Flags().GetString("key-env")
		if input.Key != "" || !channelEnvName.MatchString(name) || strings.EqualFold(name, "UAPI_TOKEN") {
			return input, invalid("Use one upstream key source: JSON key or --key-env NAME")
		}
		input.Key = os.Getenv(name)
		if input.Key == "" {
			return input, invalid("Upstream key environment variable is empty or unset")
		}
	}
	if err := input.Validate(id == 0); err != nil {
		return input, invalid(err.Error())
	}
	return input, nil
}

func (a *app) changeChannel(cmd *cobra.Command, id int) (any, error) {
	action := cmd.Name()
	input := channelapi.Write{ID: id}
	switch action {
	case "enable":
		input.Status = channelapi.Enabled
	case "disable":
		input.Status = channelapi.Disabled
	case "create", "update":
		var err error
		input, err = a.channelInput(cmd, id)
		if err != nil {
			return nil, err
		}
	}
	var headers map[string]string
	var before channelapi.View
	if id != 0 {
		var err error
		before, err = a.getChannel(id)
		if err != nil {
			return nil, err
		}
		if action == "update" && !a.yes && !a.dryRun {
			if before.Status != channelapi.Disabled {
				return nil, failure(7, "CONFIRMATION_REQUIRED", "Channel is not manually disabled", "Review --dry-run, then confirm with --yes")
			}
			headers = map[string]string{"X-UAPI-Disabled-Only": "true"}
		}
	}
	if a.dryRun {
		plan := map[string]any{"action": action, "dry_run": true, "sets_key": input.Key != "", "sets_base_url": input.BaseURL != nil}
		if id != 0 {
			plan["before"] = before
		}
		if action != "delete" {
			input.Key, input.BaseURL = "", nil
			plan["changes"] = input
		}
		return plan, nil
	}
	verifyFailed := failure(1, "VERIFY_FAILED", "Channel state could not be verified", "Inspect the current state before retrying")
	switch action {
	case "create":
		var created struct {
			ID int `json:"id"`
		}
		if err := a.call("POST", channelPath, input, &created); err != nil {
			return nil, err
		}
		if created.ID <= 0 {
			return nil, verifyFailed
		}
		id = created.ID
		verifyFailed = failure(1, "VERIFY_FAILED", "Could not verify created channel "+strconv.Itoa(id), "Inspect this ID before retrying")
	case "delete":
		if err := a.call("DELETE", channelPath+strconv.Itoa(id), nil, nil); err != nil {
			return nil, err
		}
		if _, err := a.getChannel(id); !isNotFound(err) {
			return nil, verifyFailed
		}
		return map[string]any{"id": id, "deleted": true}, nil
	default:
		if err := a.request("PUT", channelPath, input, nil, headers); err != nil {
			return nil, err
		}
	}
	if action == "update" {
		input.Status = before.Status
	}
	after, err := a.getChannel(id)
	if err != nil || !channelMatches(input, after) {
		return nil, verifyFailed
	}
	return after, nil
}

// Only compare fields visible on readback. Credentials are write-only.
func channelMatches(w channelapi.Write, v channelapi.View) bool {
	return (w.Name == "" || w.Name == v.Name) && (w.Type == 0 || w.Type == v.Type) &&
		(w.Status == 0 || w.Status == v.Status) && (w.Group == "" || w.Group == v.Group) &&
		(w.Models == "" || w.Models == v.Models) &&
		(w.Priority == nil || v.Priority != nil && *w.Priority == *v.Priority) &&
		(w.Weight == nil || v.Weight != nil && *w.Weight == *v.Weight) &&
		(w.ModelMapping == nil || v.ModelMapping != nil && *w.ModelMapping == *v.ModelMapping)
}

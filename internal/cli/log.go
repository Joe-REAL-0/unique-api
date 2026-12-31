package cli

import (
	"github.com/spf13/cobra"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type diagnosticLog struct {
	ID               int64  `json:"id"`
	CreatedAt        int64  `json:"created_at"`
	Type             int    `json:"type"`
	ModelName        string `json:"model_name"`
	Quota            int64  `json:"quota"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	Channel          int64  `json:"channel"`
	RequestID        string `json:"request_id"`
	ElapsedTime      int64  `json:"elapsed_time"`
	IsStream         bool   `json:"is_stream"`
}

func (a *app) logCommands() (*cobra.Command, *cobra.Command) {
	logs := &cobra.Command{Use: "log", Short: "Read request metadata"}
	list := command("list", "List recent log metadata", "read", a.queryLogs)
	list.Example = "uapi log list --since 1h --limit 10"
	search := command("search TEXT", "Search request ID, model or channel ID", "read", a.queryLogs)
	search.Args = cobra.ExactArgs(1)
	search.Example = "uapi log search gpt"
	logs.AddCommand(list, search)
	stats := command("stats", "Aggregate recorded consumption by model or channel", "read", a.queryLogs)
	stats.Example = "uapi stats --since 7d --group-by channel"
	stats.Flags().String("group-by", "model", "model or channel")
	for _, c := range []*cobra.Command{list, search, stats} {
		c.Flags().String("since", "7d", "Lookback duration, e.g. 1h or 7d")
	}
	return logs, stats
}

func (a *app) queryLogs(cmd *cobra.Command, args []string) (any, error) {
	since, _ := cmd.Flags().GetString("since")
	if strings.HasSuffix(since, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(since, "d"))
		if err != nil || days <= 0 || days > 106751 {
			return nil, invalid("Invalid number of days")
		}
		since = strconv.Itoa(days*24) + "h"
	}
	d, err := time.ParseDuration(since)
	end := time.Now()
	if err != nil || d <= 0 || end.Add(-d).Unix() <= 0 {
		return nil, invalid("Invalid --since duration")
	}
	q := url.Values{"start_timestamp": {strconv.FormatInt(end.Add(-d).Unix(), 10)}, "end_timestamp": {strconv.FormatInt(end.Unix(), 10)}}
	if cmd.Name() == "stats" {
		group, _ := cmd.Flags().GetString("group-by")
		if group != "model" && group != "channel" {
			return nil, invalid("Expected --group-by channel or model")
		}
		q.Set("group_by", group)
		var data struct {
			GroupBy string `json:"group_by"`
			Groups  []struct {
				Group      string `json:"group"`
				Requests   int64  `json:"requests"`
				Quota      int64  `json:"quota"`
				Prompt     int64  `json:"prompt_tokens"`
				Completion int64  `json:"completion_tokens"`
			} `json:"groups"`
			Coverage struct {
				Start   int64  `json:"start_timestamp"`
				End     int64  `json:"end_timestamp"`
				Records int64  `json:"records"`
				Source  string `json:"source"`
			} `json:"coverage"`
		}
		if err := a.call("GET", "/api/log/stat?"+q.Encode(), nil, &data); err != nil {
			return nil, err
		}
		if data.GroupBy != group || data.Groups == nil {
			return nil, failure(1, "INVALID_RESPONSE", "Missing grouped statistics", "Check server version")
		}
		return data, nil
	}
	filter := ""
	if len(args) > 0 {
		filter = strings.ToLower(args[0])
	}
	out := []diagnosticLog{}
	complete := false
	pages := 0
	const maxPages = 100
	for pages < maxPages && len(out) < a.limit {
		q.Set("p", strconv.Itoa(pages))
		var rows []diagnosticLog
		if err := a.call("GET", "/api/log/?"+q.Encode(), nil, &rows); err != nil {
			return nil, err
		}
		pages++
		for _, r := range rows {
			if filter != "" && !strings.Contains(strings.ToLower(r.ModelName), filter) && !strings.Contains(strings.ToLower(r.RequestID), filter) && strconv.FormatInt(r.Channel, 10) != filter {
				continue
			}
			if len(out) == a.limit {
				break
			}
			out = append(out, r)
		}
		if len(rows) < 10 {
			complete = len(out) < a.limit
			break
		}
	}
	return map[string]any{"logs": out, "coverage": map[string]any{"pages": pages, "complete": complete}}, nil
}

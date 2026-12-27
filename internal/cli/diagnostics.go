package cli

import (
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type diagnosticModel struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
	Source  string `json:"source"`
}

func (a *app) diagnostics() []*cobra.Command {
	status := command("status", "Show public gateway status", "read", func(*cobra.Command, []string) (any, error) {
		var data struct {
			Version   string `json:"version"`
			StartTime int64  `json:"start_time"`
		}
		err := a.call("GET", "/api/status", nil, &data)
		return data, err
	})
	status.Example = "uapi status"
	doctor := command("doctor", "Check authentication and static route configuration without upstream calls", "read", a.doctor)
	doctor.Flags().Bool("summary", false, "Omit per-route details")
	doctor.Example = "uapi doctor --summary"
	models := &cobra.Command{Use: "model", Short: "Inspect and test models"}
	list := command("list", "List models visible to clients", "read", a.visibleModels)
	list.Example = "uapi model list"
	search := command("search TEXT", "Search visible model IDs and owners", "read", a.visibleModels)
	search.Args = cobra.ExactArgs(1)
	search.Example = "uapi model search gpt"
	providers := command("providers NAME", "Show matching channels and virtual candidates in routing order", "read", a.providers)
	providers.Args = cobra.ExactArgs(1)
	providers.Example = "uapi model providers gpt-4o"
	test := command("test MODEL", "Send a minimal chat through the normal relay", "probe", a.chat)
	test.Args = cobra.ExactArgs(1)
	test.Example = "uapi model test open-code --allow-cost"
	models.AddCommand(list, search, providers, test)
	chat := command("chat MODEL MESSAGE", "Send a chat message, or use - to read stdin", "probe", a.chat)
	chat.Args = cobra.ExactArgs(2)
	chat.Example = "uapi chat open-code hello --allow-cost"
	logs, stats := a.logCommands()
	return []*cobra.Command{status, doctor, models, chat, logs, stats}
}

func (a *app) visibleModels(_ *cobra.Command, args []string) (any, error) {
	var data []diagnosticModel
	if err := a.call("GET", "/v1/models", nil, &data); err != nil {
		return nil, err
	}
	q := ""
	if len(args) > 0 {
		q = strings.ToLower(args[0])
	}
	found := data[:0]
	for _, m := range data {
		if q != "" && !strings.Contains(strings.ToLower(m.ID), q) && !strings.Contains(strings.ToLower(m.OwnedBy), q) {
			continue
		}
		m.Source = "channel"
		if m.OwnedBy == "unique-api" {
			m.Source = "virtual"
		}
		found = append(found, m)
	}
	return found, nil
}

func (a *app) providers(_ *cobra.Command, args []string) (any, error) {
	s, err := a.virtualState()
	if err != nil {
		return nil, err
	}
	route, index := findRoute(s.Routes, args[0])
	direct := []virtualChannel{}
	for _, ch := range s.Channels {
		for _, name := range strings.Split(ch.Models, ",") {
			if strings.TrimSpace(name) == args[0] {
				direct = append(direct, ch)
				break
			}
		}
	}
	source := "channel"
	if index >= 0 {
		source = "virtual"
	} else if len(direct) == 0 {
		return nil, failure(4, "NOT_FOUND", "No registered provider", "Check model name and channel registration")
	}
	return map[string]any{"name": args[0], "source": source, "candidates": route.Candidates, "channels": direct}, nil
}

func (a *app) doctor(cmd *cobra.Command, _ []string) (any, error) {
	var models []diagnosticModel
	if err := a.call("GET", "/v1/models", nil, &models); err != nil {
		return nil, err
	}
	s, err := a.virtualState()
	if err != nil {
		return nil, err
	}
	issues := []string{}
	if len(models) == 0 {
		issues = append(issues, "no models visible")
	}
	for _, r := range s.Routes {
		check := checkVirtualRoute(r, s.Routes, s.Channels)
		for _, issue := range check.Issues {
			issues = append(issues, r.Name+": "+issue)
		}
	}
	out := map[string]any{"authenticated": true, "model_count": len(models), "route_count": len(s.Routes), "channel_count": len(s.Channels), "issues": issues, "ok": len(issues) == 0}
	if summary, _ := cmd.Flags().GetBool("summary"); !summary {
		out["routes"] = s.Routes
		out["runtime"] = s.Runtime
	}
	return out, nil
}

func (a *app) chat(_ *cobra.Command, args []string) (any, error) {
	message := "Reply with OK."
	if len(args) == 2 {
		message = args[1]
		if message == "-" {
			const max = 4 << 20
			input, err := io.ReadAll(io.LimitReader(os.Stdin, max+1))
			if err != nil || len(input) > max {
				return nil, invalid("Cannot read message (max 4 MiB)")
			}
			message = string(input)
		}
	}
	if strings.TrimSpace(message) == "" || strings.TrimSpace(args[0]) == "" {
		return nil, invalid("Model and message are required")
	}
	body := map[string]any{"model": args[0], "messages": []map[string]string{{"role": "user", "content": message}}}
	if len(args) == 1 {
		body["max_tokens"] = 8
	}
	var result struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
			Total      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := a.call("POST", "/v1/chat/completions", body, &result); err != nil {
		return nil, err
	}
	if len(result.Choices) == 0 {
		return nil, failure(1, "NO_COMPLETION", "No chat choice returned", "Check the model's chat support")
	}
	return result, nil
}

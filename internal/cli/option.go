package cli

import (
	"github.com/songquanpeng/one-api/internal/agentoptions"
	"github.com/spf13/cobra"
)

func (a *app) option() *cobra.Command {
	group := &cobra.Command{Use: "option", Short: "Manage allowlisted server options"}
	fetch := func() (map[string]string, error) {
		var data []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := a.call("GET", "/api/option/", nil, &data); err != nil {
			return nil, err
		}
		settings := map[string]string{}
		for _, v := range data {
			if agentoptions.Valid(v.Key, v.Value) {
				settings[v.Key] = v.Value
			}
		}
		return settings, nil
	}
	list := command("list", "List safe settings", "read", func(*cobra.Command, []string) (any, error) { return fetch() })
	list.Example = "uapi option list"
	get := command("get KEY", "Show a setting", "read", func(_ *cobra.Command, args []string) (any, error) {
		settings, err := fetch()
		if err != nil {
			return nil, err
		}
		value, ok := settings[args[0]]
		if !ok {
			return nil, failure(4, "NOT_FOUND", "Unknown or restricted option", "Use uapi option list")
		}
		return map[string]string{"key": args[0], "value": value}, nil
	})
	get.Args = cobra.ExactArgs(1)
	get.Example = "uapi option get RetryTimes"
	set := command("set KEY VALUE", "Modify a safe setting", "dangerous", func(_ *cobra.Command, args []string) (any, error) {
		k, v := args[0], args[1]
		if !agentoptions.Valid(k, v) {
			return nil, invalid("Invalid option key or value")
		}
		before, err := fetch()
		if err != nil {
			return nil, err
		}
		change := map[string]any{"key": k, "before": before[k], "after": v, "dry_run": a.dryRun}
		if !a.dryRun && before[k] != v {
			if err := a.call("PUT", "/api/option/", map[string]string{"key": k, "value": v}, nil); err != nil {
				return nil, err
			}
			after, err := fetch()
			if err != nil {
				return nil, err
			}
			if after[k] != v {
				return nil, failure(1, "VERIFY_FAILED", "Setting did not match the requested value", "Use uapi option list")
			}
		}
		return change, nil
	})
	set.Args = cobra.ExactArgs(2)
	set.Example = "uapi option set RetryTimes 2 --dry-run"
	group.AddCommand(list, get, set)
	return group
}

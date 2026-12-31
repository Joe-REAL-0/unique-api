package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/songquanpeng/one-api/internal/client"
	"github.com/songquanpeng/one-api/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var version = "dev"

type app struct {
	dryRun, yes, allowCost          bool
	file, format, fields, tokenFile string
	timeout                         time.Duration
	limit                           int
	api                             *client.Client
}

func failure(exit int, code, message, suggestion string) error {
	return &client.Error{Exit: exit, Code: code, Message: message, Suggestion: suggestion}
}
func invalid(msg string) error  { return failure(2, "INVALID_INPUT", msg, "Use uapi schema or --help") }
func isNotFound(err error) bool { var e *client.Error; return errors.As(err, &e) && e.Exit == 4 }
func readJSON(file string, out any) error {
	if file == "" {
		return invalid("Supply --file PATH or --file - for stdin")
	}
	f := os.Stdin
	if file != "-" {
		var err error
		f, err = os.Open(file)
		if err != nil {
			return invalid("Cannot open input file")
		}
		defer f.Close()
	}
	r := &io.LimitedReader{R: f, N: (4 << 20) + 1}
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF || r.N == 0 {
		return invalid("Expected a single JSON document with known fields (max 4 MiB)")
	}
	return nil
}
func (a *app) call(method, path string, body, out any) error {
	return a.request(method, path, body, out, nil)
}
func (a *app) request(method, path string, body, out any, headers map[string]string) error {
	if a.dryRun && (method != "GET" || strings.Contains(path, "update_balance")) {
		return invalid("Dry run cannot perform this request")
	}
	if a.api == nil {
		p, err := a.connection()
		if err != nil {
			return err
		}
		token := strings.TrimSpace(os.Getenv("UAPI_TOKEN"))
		if a.tokenFile != "" || (token == "" && p.TokenFile != "") {
			b, err := os.ReadFile(p.TokenFile)
			if err != nil {
				return invalid("Cannot read token file")
			}
			token = strings.TrimSpace(string(b))
		}
		if token == "" && path != "/api/status" {
			return failure(3, "NO_TOKEN", "No credential configured", "Set UAPI_TOKEN or --token-file")
		}
		a.api = client.New(p.URL, token, a.timeout)
	}
	return a.api.Request(method, path, body, out, headers)
}

type handler func(*cobra.Command, []string) (any, error)

func command(use, short, risk string, run handler) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, Annotations: map[string]string{"risk": risk}}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		data, err := run(c, args)
		if err != nil {
			return err
		}
		format, _ := c.Flags().GetString("output")
		fields, _ := c.Flags().GetString("fields")
		return output.Print(c.OutOrStdout(), data, format, fields)
	}
	return cmd
}

func Run(args []string, stdout, stderr io.Writer) int {
	a := new(app)
	root := &cobra.Command{Use: "uapi", Short: "Manage Unique API", SilenceErrors: true, SilenceUsage: true}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	f := root.PersistentFlags()
	f.BoolVar(&a.dryRun, "dry-run", false, "preview a write without applying it")
	f.BoolVar(&a.yes, "yes", false, "confirm a destructive change")
	f.BoolVar(&a.allowCost, "allow-cost", false, "authorize upstream requests and possible charges")
	f.DurationVar(&a.timeout, "timeout", 60*time.Second, "timeout per HTTP request")
	f.IntVar(&a.limit, "limit", 20, "maximum records for paginated queries")
	f.StringVar(&a.file, "file", "", "JSON file, or - for stdin")
	f.StringVar(&a.tokenFile, "token-file", "", "read credential from this file")
	f.StringVar(&a.format, "output", "json", "json, compact or table")
	f.StringVar(&a.fields, "fields", "", "comma-separated output fields")
	root.PersistentPreRunE = func(c *cobra.Command, args []string) error {
		if a.limit < 1 || a.timeout <= 0 || (a.format != "json" && a.format != "compact" && a.format != "table") {
			return invalid("Invalid limit, timeout or output format")
		}
		risk := c.Annotations["risk"]
		if a.dryRun && risk != "write" && risk != "dangerous" {
			return invalid("Dry run only applies to writes")
		}
		if risk == "probe" && !a.allowCost {
			return failure(7, "COST_APPROVAL_REQUIRED", "This operation contacts upstream services", "Obtain approval before using --allow-cost")
		}
		if risk == "dangerous" && !a.yes && !a.dryRun {
			return failure(7, "CONFIRMATION_REQUIRED", "Destructive operation", "Review --dry-run, then confirm with --yes")
		}
		return nil
	}
	root.AddCommand(a.config(), a.channel(), a.virtual(), a.option(), command("version", "Show CLI version", "read", func(*cobra.Command, []string) (any, error) { return map[string]string{"version": version}, nil }))
	root.AddCommand(a.diagnostics()...)
	schema := command("schema [COMMAND ...]", "Describe command parameters and side effects", "read", describe)
	schema.Args = cobra.ArbitraryArgs
	schema.Example = "uapi schema virtual add"
	root.AddCommand(schema)
	err := root.Execute()
	if err == nil {
		return 0
	}
	var e *client.Error
	if !errors.As(err, &e) {
		e = &client.Error{Exit: 2, Code: "INVALID_COMMAND", Message: "Command or parameters invalid", Suggestion: "Use uapi schema or --help"}
	}
	_ = json.NewEncoder(stdout).Encode(map[string]any{"ok": false, "error": e})
	return e.Exit
}

func describe(c *cobra.Command, args []string) (any, error) {
	target, rest, err := c.Root().Find(args)
	if err != nil || len(rest) > 0 {
		return nil, invalid("Unknown command")
	}
	info := schemaFor(target)
	if target.HasParent() {
		info["global_flags"] = schemaFlags(target.InheritedFlags())
	}
	return info, nil
}
func schemaFor(c *cobra.Command) map[string]any {
	info := map[string]any{"command": c.CommandPath(), "summary": c.Short, "usage": c.Use}
	if c.HasSubCommands() {
		var children []any
		for _, child := range c.Commands() {
			if child.IsAvailableCommand() {
				children = append(children, schemaFor(child))
			}
		}
		info["commands"] = children
	}
	if risk := c.Annotations["risk"]; risk != "" {
		info["risk"] = risk
		info["may_cost"] = risk == "probe"
		info["writes"] = risk == "write" || risk == "dangerous"
		info["example"] = c.Example
		if c.Long != "" {
			info["details"] = c.Long
		}
		required := []string{}
		if risk == "probe" {
			required = append(required, "allow-cost")
		}
		if risk == "dangerous" {
			required = append(required, "yes (unless --dry-run)")
		}
		switch c.CommandPath() {
		case "uapi virtual apply", "uapi channel create", "uapi channel update":
			required = append(required, "file")
		}
		info["required_global_flags"] = required
	}
	info["flags"] = schemaFlags(c.LocalNonPersistentFlags(), c.PersistentFlags())
	return info
}
func schemaFlags(sets ...*pflag.FlagSet) map[string]any {
	flags := map[string]any{}
	visit := func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" {
			return
		}
		flags[f.Name] = map[string]any{"type": f.Value.Type(), "description": f.Usage, "default": f.DefValue, "required": len(f.Annotations[cobra.BashCompOneRequiredFlag]) > 0}
	}
	for _, set := range sets {
		set.VisitAll(visit)
	}
	return flags
}

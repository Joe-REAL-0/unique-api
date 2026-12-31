package cli

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

type profile struct {
	URL       string `json:"url"`
	TokenFile string `json:"token_file,omitempty"`
}
type settings struct {
	Active   string             `json:"active"`
	Profiles map[string]profile `json:"profiles"`
}

func loadSettings() (settings, string, error) {
	path := os.Getenv("UAPI_CONFIG")
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return settings{}, "", err
		}
		path = filepath.Join(dir, "uapi", "config.json")
	}
	var s settings
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings{"default", map[string]profile{"default": {URL: "http://localhost:3000"}}}, path, nil
	}
	if err != nil || json.Unmarshal(data, &s) != nil || s.Profiles[s.Active].URL == "" {
		return s, path, invalid("Cannot read connection profiles")
	}
	return s, path, nil
}
func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return invalid("Use an HTTP(S) server URL without credentials, query or fragment")
	}
	return nil
}
func (a *app) connection() (profile, error) {
	s, _, err := loadSettings()
	if err != nil {
		return profile{}, err
	}
	p := s.Profiles[s.Active]
	if u := strings.TrimRight(os.Getenv("UAPI_URL"), "/"); u != "" && u != p.URL {
		p = profile{URL: u}
	}
	if a.tokenFile != "" {
		p.TokenFile = a.tokenFile
	}
	return p, validateURL(p.URL)
}
func (a *app) config() *cobra.Command {
	group := &cobra.Command{Use: "config", Short: "Manage local profiles (credentials are never saved inline)"}
	show := command("show", "Show effective endpoint and credential source", "read", func(*cobra.Command, []string) (any, error) {
		p, err := a.connection()
		if err != nil {
			return nil, err
		}
		s, _, err := loadSettings()
		if err != nil {
			return nil, err
		}
		source := "none"
		if p.TokenFile != "" {
			source = "file"
		}
		if os.Getenv("UAPI_TOKEN") != "" && a.tokenFile == "" {
			source = "environment"
		}
		return map[string]string{"active": s.Active, "url": p.URL, "credential": source}, nil
	})
	show.Example = "uapi config show"
	group.AddCommand(show)
	for _, action := range []string{"init", "set", "use"} {
		action := action
		var endpoint string
		use := action + " [NAME]"
		if action == "use" {
			use = "use NAME"
		}
		cmd := command(use, "Update local connection profile", "write", func(_ *cobra.Command, args []string) (any, error) {
			s, path, err := loadSettings()
			if err != nil {
				return nil, err
			}
			name := s.Active
			if len(args) > 0 {
				name = args[0]
			}
			if name == "" {
				return nil, invalid("Empty profile name")
			}
			p, ok := s.Profiles[name]
			if action == "use" {
				if !ok {
					return nil, invalid("Unknown profile")
				}
				s.Active = name
			} else {
				if endpoint != "" {
					endpoint = strings.TrimRight(endpoint, "/")
					if err := validateURL(endpoint); err != nil {
						return nil, err
					}
					if p.URL != endpoint {
						p = profile{URL: endpoint}
					}
				}
				if p.URL == "" {
					return nil, invalid("New profiles require --url")
				}
				if a.tokenFile != "" {
					p.TokenFile, err = filepath.Abs(a.tokenFile)
					if err != nil {
						return nil, err
					}
				}
				s.Profiles[name] = p
				if action == "init" {
					s.Active = name
				}
			}
			if !a.dryRun {
				if err := saveSettings(path, s); err != nil {
					return nil, failure(1, "CONFIG_IO", "Cannot save profile", "Check UAPI_CONFIG and file permissions")
				}
			}
			return map[string]any{"active": s.Active, "profile": name, "url": p.URL, "dry_run": a.dryRun}, nil
		})
		cmd.Args = cobra.MaximumNArgs(1)
		cmd.Example = "uapi config " + action + " local"
		if action == "use" {
			cmd.Args = cobra.ExactArgs(1)
		} else {
			cmd.Flags().StringVar(&endpoint, "url", "", "server base URL without /v1")
			cmd.Example += " --url http://localhost:3000 --token-file .api-token"
		}
		group.AddCommand(cmd)
	}
	return group
}
func saveSettings(path string, s settings) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".uapi-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(s); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

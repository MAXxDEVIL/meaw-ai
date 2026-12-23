package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Profile struct {
	BaseURL string `toml:"base_url"`
	Model   string
	KeyEnv  string `toml:"key_env"`
}

type Config struct {
	Default  string
	Profiles map[string]Profile
}

func Load() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	var c Config
	_, err = toml.DecodeFile(filepath.Join(home, ".meaw", "config.toml"), &c)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	if c.Profiles == nil {
		c.Profiles = make(map[string]Profile)
	}
	if _, ok := c.Profiles["local"]; !ok {
		c.Profiles["local"] = Profile{BaseURL: "http://127.0.0.1:11434/v1"}
	}
	if c.Default == "" {
		c.Default = "local"
	}
	if endpoint := os.Getenv("MEAW_BASE_URL"); endpoint != "" {
		c.Profiles["env"] = Profile{endpoint, os.Getenv("MEAW_MODEL"), "MEAW_API_KEY"}
		c.Default = "env"
	}
	if _, ok := c.Profiles[c.Default]; !ok {
		return c, fmt.Errorf("unknown default profile %q", c.Default)
	}
	for name, p := range c.Profiles {
		u, err := url.Parse(p.BaseURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return c, fmt.Errorf("invalid base_url for %q", name)
		}
		local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
		if u.Scheme != "https" && (!local || u.Scheme != "http") {
			return c, fmt.Errorf("%q requires HTTPS", name)
		}
		if !local && p.Model == "" {
			return c, fmt.Errorf("missing model for %q", name)
		}
		p.BaseURL = strings.TrimRight(p.BaseURL, "/")
		c.Profiles[name] = p
	}
	return c, nil
}

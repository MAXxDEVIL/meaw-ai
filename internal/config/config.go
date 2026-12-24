package config

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type Profile struct {
	BaseURL  string `toml:"base_url"`
	Model    string
	KeyEnv   string `toml:"key_env"`
	Provider string
}

const (
	GeminiURL = "https://generativelanguage.googleapis.com/v1beta"
	RouterURL = "https://openrouter.ai/api/v1"
)

func presets() map[string]Profile {
	return map[string]Profile{
		"local":       {BaseURL: "http://127.0.0.1:11434/v1"},
		"lmstudio":    {BaseURL: "http://127.0.0.1:1234/v1"},
		"mlx":         {BaseURL: "http://127.0.0.1:8080/v1"},
		"openai":      {"https://api.openai.com/v1", "gpt-4.1-mini", "OPENAI_API_KEY", "openai"},
		"anthropic":   {"https://api.anthropic.com/v1", "claude-sonnet-5-6", "ANTHROPIC_API_KEY", "anthropic"},
		"gemini":      {GeminiURL, "gemini-3.8-flash", "GEMINI_API_KEY", "gemini"},
		"openrouter":  {RouterURL, "openrouter/free", "OPENROUTER_API_KEY", "openai"},
		"groq":        {"https://api.groq.com/openai/v1", "openai/gpt-oss-120b", "GROQ_API_KEY", "openai"},
		"huggingface": {"https://router.huggingface.co/v1", "openai/gpt-oss-120b", "HF_TOKEN", "openai"},
		"cerebras":    {"https://api.cerebras.ai/v1", "gpt-oss-120b", "CEREBRAS_API_KEY", "openai"},
		"deepseek":    {"https://api.deepseek.com", "deepseek-flash", "DEEPSEEK_API_KEY", "openai"},
		"mistral":     {"https://api.mistral.ai/v1", "mistral-small-latest", "MISTRAL_API_KEY", "openai"},
		"xai":         {"https://api.x.ai/v1", "grok-4.6", "XAI_API_KEY", "openai"},
		"together":    {"https://api.together.ai/v1", "MiniMaxAI/MiniMax-M3.1-Flash", "TOGETHER_API_KEY", "openai"},
	}
}

type Config struct {
	Default  string
	Profiles map[string]Profile
	Theme    map[string]string
}

func DefaultTheme() map[string]string {
	return map[string]string{
		"background": "#0D0D12", "surface": "#17171F", "primary": "#926EE4",
		"secondary": "#B794F6", "text": "#E4E4E7", "muted": "#858595",
		"success": "#50FA7B", "error": "#FF5555", "warning": "#F1FA8C",
	}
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
	defaults := DefaultTheme()
	hex := regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)
	for key, value := range c.Theme {
		if defaults[key] == "" || !hex.MatchString(value) {
			return c, fmt.Errorf("invalid theme.%s: expected a known color and #RRGGBB", key)
		}
	}
	if c.Profiles == nil {
		c.Profiles = make(map[string]Profile)
	}
	for name, p := range presets() {
		if _, ok := c.Profiles[name]; !ok {
			c.Profiles[name] = p
		}
	}
	if c.Default == "" {
		c.Default = "local"
	}
	if endpoint := os.Getenv("MEAW_BASE_URL"); endpoint != "" {
		c.Profiles["env"] = Profile{BaseURL: endpoint, Model: os.Getenv("MEAW_MODEL"), KeyEnv: "MEAW_API_KEY"}
		c.Default = "env"
	}
	if _, ok := c.Profiles[c.Default]; !ok {
		return c, fmt.Errorf("unknown default profile %q", c.Default)
	}
	for name, p := range c.Profiles {
		if err := validate(name, &p); err != nil {
			return c, err
		}
		c.Profiles[name] = p
	}
	return c, nil
}

func validate(name string, p *Profile) error {
	switch p.Provider {
	case "", "openai", "gemini", "anthropic":
	default:
		return fmt.Errorf("invalid provider for %q", name)
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("invalid base_url for %q", name)
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && (!local || u.Scheme != "http") {
		return fmt.Errorf("%q requires HTTPS", name)
	}
	if !local && p.Model == "" {
		return fmt.Errorf("missing model for %q", name)
	}
	p.BaseURL = strings.TrimRight(p.BaseURL, "/")
	return nil
}

// LocalProfiles excludes user overrides so discovery never probes a remote URL.
func (c Config) LocalProfiles() map[string]Profile {
	out := make(map[string]Profile)
	for name, preset := range presets() {
		p := c.Profiles[name]
		if preset.KeyEnv == "" && p.BaseURL == preset.BaseURL && p.KeyEnv == "" {
			out[name] = preset
		}
	}
	return out
}

func (c Config) Endpoint(name, endpoint, model string, keyed bool) (Profile, string, error) {
	if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`).MatchString(name) || name == "env" {
		return Profile{}, "", errors.New("use a lowercase profile name starting with a letter (letters, digits and underscores)")
	}
	if _, exists := c.Profiles[name]; exists {
		return Profile{}, "", errors.New("profile already exists")
	}
	p := Profile{BaseURL: endpoint, Model: model, Provider: "openai"}
	if keyed {
		p.KeyEnv = "MEAW_ENDPOINT_" + strings.ToUpper(name) + "_KEY"
	}
	if err := validate(name, &p); err != nil {
		return Profile{}, "", err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "\n[profiles.%s]\n", name)
	err := toml.NewEncoder(&b).Encode(p)
	return p, b.String(), err
}

func AppendProfile(text string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".meaw")
	path := filepath.Join(dir, "config.toml")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("config.toml is a link or special file; edit it manually")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var check Config
	if _, err := toml.Decode(string(old)+text, &check); err != nil {
		return errors.New("cannot append profile to current config.toml; check for conflicts")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "config-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(string(old) + text)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	current, err := os.ReadFile(path)
	if (err != nil && !errors.Is(err, os.ErrNotExist)) || !bytes.Equal(current, old) {
		return errors.New("config.toml changed during save")
	}
	return os.Rename(f.Name(), path)
}

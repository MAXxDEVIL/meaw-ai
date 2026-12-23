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
		switch p.Provider {
		case "", "openai", "gemini", "anthropic":
		default:
			return c, fmt.Errorf("invalid provider for %q", name)
		}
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

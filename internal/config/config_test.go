package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEndpoint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MEAW_BASE_URL", "http://localhost:8000/v1")
	const original = "# keep me\ndefault = 'local'\n[profiles.local]\nbase_url='https://example.org'\nmodel='demo'"
	if err := AppendProfile(original); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || len(c.LocalProfiles()) != 2 {
		t.Fatal(c, err)
	}
	for _, test := range [][3]string{
		{"openai", "https://example.org", "demo"}, {"bad.name", "https://example.org", "demo"},
		{"demo", "http://example.org", "demo"}, {"demo", "https://example.org", ""},
		{"demo", "https://user:pass@example.org", "demo"}, {"demo", "https://example.org?key=x", "demo"},
	} {
		if _, _, err := c.Endpoint(test[0], test[1], test[2], false); err == nil {
			t.Fatal("accepted", test)
		}
	}
	p, text, err := c.Endpoint("demo", "https://example.org/v1/", "test", true)
	if err != nil || p.KeyEnv != "MEAW_ENDPOINT_DEMO_KEY" {
		t.Fatal(p, err)
	}
	if err := AppendProfile(text); err != nil {
		t.Fatal(err)
	}
	if AppendProfile(text) == nil {
		t.Fatal("overwrote profile")
	}
	b, err := os.ReadFile(filepath.Join(home, ".meaw", "config.toml"))
	if err != nil || !strings.HasPrefix(string(b), original) || strings.Contains(string(b), "8000") {
		t.Fatal(string(b), err)
	}
	t.Setenv("MEAW_BASE_URL", "")
	c, err = Load()
	if err != nil || c.Default != "local" || c.Profiles["demo"] != p {
		t.Fatal(c, err)
	}
}

func TestProfiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MEAW_BASE_URL", "")
	dir := filepath.Join(home, ".meaw")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`default="cloud"
[profiles.cloud]
base_url="https://example.com/v1/"
model="demo"
key_env="CLOUD_KEY"`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || c.Default != "cloud" || c.Profiles["cloud"].KeyEnv != "CLOUD_KEY" || c.Profiles["cloud"].BaseURL != "https://example.com/v1" {
		t.Fatal(c, err)
	}
	t.Setenv("MEAW_BASE_URL", "http://localhost:8888/v1")
	c, err = Load()
	if err != nil || c.Default != "env" {
		t.Fatal(c, err)
	}
	t.Setenv("MEAW_BASE_URL", "http://example.com")
	if _, err := Load(); err == nil {
		t.Fatal("accepted plaintext remote endpoint")
	}
}

func TestTheme(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MEAW_BASE_URL", "")
	if err := AppendProfile("[theme]\nprimary='#abcdef'\n"); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || c.Theme["primary"] != "#abcdef" {
		t.Fatal(c, err)
	}
	if err := AppendProfile("text='not a color'\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("accepted invalid theme")
	}
}

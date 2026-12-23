package config

import (
	"os"
	"path/filepath"
	"testing"
)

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

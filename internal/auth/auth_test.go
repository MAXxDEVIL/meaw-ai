package auth

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRouterExchange(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	p := config.Profile{BaseURL: config.RouterURL, KeyEnv: "TEST_ROUTER_KEY"}
	t.Setenv(p.KeyEnv, "")
	old := http.DefaultTransport
	local := &http.Client{Transport: old, Timeout: 2 * time.Second}
	t.Cleanup(func() { http.DefaultTransport = old })
	var challenge string
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		var data map[string]string
		if req.URL.String() != config.RouterURL+"/auth/keys" || json.NewDecoder(req.Body).Decode(&data) != nil || data["code"] != "demo" || oauth2.S256ChallengeFromVerifier(data["code_verifier"]) != challenge {
			t.Fatal("invalid exchange")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"key":"mock"}`))}, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := Link(ctx, p, func(link string) {
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		challenge = u.Query().Get("code_challenge")
		callback := strings.Replace(u.Query().Get("callback_url"), "localhost", "127.0.0.1", 1)
		resp, err := local.Get(callback + "?code=demo")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	})
	if err != nil {
		t.Fatal(err)
	}
	if key, _, err := Resolve(ctx, p); err != nil || key != "mock" {
		t.Fatal("missing credential")
	}
}

func TestKeyring(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	p := config.Profile{BaseURL: "https://example.org", KeyEnv: "TEST_MEAW_KEY"}
	t.Setenv(p.KeyEnv, "")
	if err := Save(p, "stored"); err != nil {
		t.Fatal(err)
	}
	if key, _, err := Resolve(t.Context(), p); err != nil || key != "stored" {
		t.Fatal("missing stored key")
	}
	other := p
	other.BaseURL = "https://example.com"
	if _, _, err := Resolve(t.Context(), other); err == nil {
		t.Fatal("key crossed endpoints")
	}
	t.Setenv(p.KeyEnv, "override")
	if key, _, err := Resolve(t.Context(), p); err != nil || key != "override" {
		t.Fatal("environment ignored")
	}
	t.Setenv(p.KeyEnv, "")
	if err := Logout(p); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Resolve(t.Context(), p); err == nil {
		t.Fatal("logout retained credential")
	}
}

func TestOAuthCallback(t *testing.T) {
	t.Setenv("MEAW_GOOGLE_CLIENT_ID", "fixture")
	t.Setenv("MEAW_GOOGLE_CLIENT_SECRET", "private-fixture")
	t.Setenv("MEAW_GOOGLE_PROJECT", "example")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := Link(ctx, config.Profile{BaseURL: config.GeminiURL}, func(link string) {
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("client_secret") != "" {
			t.Fatal("bad authorization URL")
		}
		for _, state := range []string{"invalid", q.Get("state")} {
			resp, err := http.Get(q.Get("redirect_uri") + "?error=access_denied&state=" + state)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if state == "invalid" && resp.StatusCode != 404 {
				t.Fatal("unexpected state accepted")
			}
		}
	})
	if err == nil || err.Error() != "authorization declined" {
		t.Fatal(err)
	}
}

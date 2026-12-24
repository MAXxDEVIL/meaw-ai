package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/MAXxDEVIL/meaw-ai/internal/config"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

const service = "meaw-ai"

type credential struct {
	Key   string        `json:",omitempty"`
	Token *oauth2.Token `json:",omitempty"`
}

func account(p config.Profile) string { return p.BaseURL + "|" + p.KeyEnv }

// Source reports stored credentials without refreshing tokens or contacting providers.
func Source(p config.Profile) string {
	if p.KeyEnv == "" {
		return "no key"
	}
	if os.Getenv(p.KeyEnv) != "" {
		return "env " + p.KeyEnv
	}
	value, err := keyring.Get(service, account(p))
	if errors.Is(err, keyring.ErrNotFound) {
		return "unset"
	}
	var c credential
	if err != nil || json.Unmarshal([]byte(value), &c) != nil {
		return "keyring unavailable"
	}
	if c.Token != nil {
		return "linked"
	}
	if c.Key != "" {
		return "keyring"
	}
	return "unset"
}

func store(p config.Profile, c credential) error {
	data, err := json.Marshal(c)
	if err != nil || keyring.Set(service, account(p), string(data)) != nil {
		return fmt.Errorf("cannot save to OS keyring; use %s instead", p.KeyEnv)
	}
	return nil
}

func Save(p config.Profile, key string) error {
	if p.KeyEnv == "" || strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
		return errors.New("expected a nonempty API key for a keyed profile")
	}
	return store(p, credential{Key: strings.TrimSpace(key)})
}

func Logout(p config.Profile) error {
	err := keyring.Delete(service, account(p))
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("cannot remove credential from OS keyring")
	}
	return nil
}

func Resolve(ctx context.Context, p config.Profile) (string, bool, error) {
	if p.KeyEnv == "" {
		return "", false, nil
	}
	if key := os.Getenv(p.KeyEnv); key != "" {
		return key, false, nil
	}
	value, err := keyring.Get(service, account(p))
	var c credential
	if err != nil || json.Unmarshal([]byte(value), &c) != nil || (c.Key == "" && c.Token == nil) {
		if p.KeyEnv == "MEAW_API_KEY" {
			return "", false, nil
		}
		return "", false, fmt.Errorf("use /login or set %s", p.KeyEnv)
	}
	if c.Token == nil {
		return c.Key, false, nil
	}
	if p.BaseURL != config.GeminiURL {
		return "", false, errors.New("unexpected linked account endpoint")
	}
	if !c.Token.Valid() {
		cfg, err := googleConfig()
		if err != nil {
			return "", false, err
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		c.Token, err = cfg.TokenSource(ctx, c.Token).Token()
		if err != nil {
			return "", false, errors.New("could not refresh Google credentials; use /link gemini")
		}
		if err := store(p, c); err != nil {
			return "", false, err
		}
	}
	return c.Token.AccessToken, true, nil
}

func googleConfig() (oauth2.Config, error) {
	cfg := oauth2.Config{
		ClientID: os.Getenv("MEAW_GOOGLE_CLIENT_ID"), ClientSecret: os.Getenv("MEAW_GOOGLE_CLIENT_SECRET"),
		Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams},
		Scopes:   []string{"https://www.googleapis.com/auth/cloud-platform"},
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" || os.Getenv("MEAW_GOOGLE_PROJECT") == "" {
		return cfg, errors.New("set MEAW_GOOGLE_CLIENT_ID, MEAW_GOOGLE_CLIENT_SECRET and MEAW_GOOGLE_PROJECT for desktop OAuth")
	}
	return cfg, nil
}

// Link accepts one loopback callback. The path nonce binds it to this attempt.
func Link(ctx context.Context, p config.Profile, show func(string)) error {
	var cfg oauth2.Config
	var err error
	switch p.BaseURL {
	case config.GeminiURL:
		cfg, err = googleConfig()
		if err != nil {
			return err
		}
	case config.RouterURL:
	default:
		return errors.New("browser login supports gemini and openrouter; use /login for an API key")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	path := "/callback/" + rand.Text()
	state := rand.Text()
	verify := oauth2.GenerateVerifier()
	code := make(chan string, 1)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != path || p.BaseURL == config.GeminiURL && q.Get("state") != state {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = io.WriteString(w, "Return to Meaw to check sign-in. You may close this tab.")
		select {
		case code <- q.Get("code"):
		default:
		}
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Close() }()
	redirect := "http://" + listener.Addr().String() + path
	if p.BaseURL == config.RouterURL {
		redirect = strings.Replace(redirect, "127.0.0.1", "localhost", 1)
		show("https://openrouter.ai/auth?" + url.Values{"callback_url": {redirect}, "code_challenge": {oauth2.S256ChallengeFromVerifier(verify)}, "code_challenge_method": {"S256"}}.Encode())
	} else {
		cfg.RedirectURL = redirect
		show(cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verify)))
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case value := <-code:
		if value == "" {
			return errors.New("authorization declined")
		}
		if p.BaseURL == config.RouterURL {
			return exchangeRouter(ctx, p, value, verify)
		}
		token, err := cfg.Exchange(ctx, value, oauth2.VerifierOption(verify))
		if err != nil {
			return errors.New("could not exchange Google authorization code")
		}
		return store(p, credential{Token: token})
	}
}

func exchangeRouter(ctx context.Context, p config.Profile, code, verifier string) error {
	data, _ := json.Marshal(map[string]string{"code": code, "code_verifier": verifier, "code_challenge_method": "S256"})
	req, err := http.NewRequestWithContext(ctx, "POST", config.RouterURL+"/auth/keys", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("OpenRouter connection failed")
	}
	defer func() { _ = resp.Body.Close() }()
	var result struct{ Key string }
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&result) != nil || result.Key == "" {
		return errors.New("OpenRouter token exchange failed")
	}
	return Save(p, result.Key)
}

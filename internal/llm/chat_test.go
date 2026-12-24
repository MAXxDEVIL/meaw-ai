package llm

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MAXxDEVIL/meaw-ai/internal/config"
)

func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected discovery request")
		}
		_, _ = fmt.Fprint(w, `{"data":[{"id":"first"},{"id":"\u001b[31m"},{"id":"second"}]}`)
	}))
	defer server.Close()
	c := Client{Profile: config.Profile{BaseURL: server.URL + "/v1"}}
	ids, err := c.ListModels(t.Context())
	if err != nil || strings.Join(ids, ",") != "first,second" {
		t.Fatal(ids, err)
	}
}

func TestStreaming(t *testing.T) {
	t.Setenv("TEST_TOKEN", "test")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("bad request")
		}
		_, _ = fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"OK"}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"read_file","arguments":"{\"pa"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"th\":\"a\"}"}}]},"finish_reason":"tool_calls"}]}

data: {"choices":[],"usage":{"total_tokens":12,"prompt_tokens":7}}

data: [DONE]
`)
	}))
	defer server.Close()
	c := Client{Profile: config.Profile{Model: "test", BaseURL: server.URL + "/v1", KeyEnv: "TEST_TOKEN"}}
	var text string
	msg, n, err := c.Stream(t.Context(), nil, nil, func(s string) { text += s })
	if err != nil || n != 12 || msg.InputTokens != 7 || text != "OK" || len(msg.Calls) != 1 || msg.Calls[0].Function.Arguments != `{"path":"a"}` {
		t.Fatal(msg, n, err)
	}
}

func TestTruncated(t *testing.T) {
	if _, _, err := parse(strings.NewReader(`data: {"choices":[{"delta":{"content":"partial"}}]}`), func(string) {}); err == nil {
		t.Fatal("accepted unfinished stream")
	}
}

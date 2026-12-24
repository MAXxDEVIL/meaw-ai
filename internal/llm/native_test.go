package llm

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MAXxDEVIL/meaw-ai/internal/config"
)

func TestNativeRoundTrip(t *testing.T) {
	t.Setenv("TEST_NATIVE_KEY", "fixture")
	for _, tc := range []struct{ provider, path, header, schema, toolResult, stream string }{
		{"anthropic", "/messages", "X-Api-Key", "input_schema", "tool_result", `data: {"type":"message_start","message":{"usage":{"input_tokens":3}}}
data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"ok"}}
data: {"type":"content_block_start","content_block":{"type":"tool_use","id":"abc","name":"read_file"}}
data: {"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}
data: {"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":"\"file\"}"}}
data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}
data: {"type":"message_stop"}
`},
		{"gemini", "/models/demo:streamGenerateContent?alt=sse", "X-Goog-Api-Key", "functionDeclarations", "functionResponse", `data: {"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}
data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"read_file","args":{"path":"file"}},"thoughtSignature":"sig"}]},"finishReason":"STOP"}],"usageMetadata":{"totalTokenCount":8,"promptTokenCount":3}}
`},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				body := string(data)
				if r.URL.RequestURI() != tc.path || r.Header.Get(tc.header) != "fixture" || !strings.Contains(body, tc.schema) || strings.Contains(body, "fixture") {
					t.Error("bad provider request")
				}
				if strings.Contains(body, "returned-value") {
					if !strings.Contains(body, tc.toolResult) || tc.provider == "gemini" && !strings.Contains(body, "thoughtSignature") {
						t.Error("tool context missing")
					}
				}
				_, _ = fmt.Fprint(w, tc.stream)
			}))
			defer srv.Close()
			client := Client{Profile: config.Profile{BaseURL: srv.URL, KeyEnv: "TEST_NATIVE_KEY", Model: "demo", Provider: tc.provider}}
			tools := []any{object{"function": object{"name": "read_file", "description": "Read", "parameters": object{"type": "object", "properties": object{"path": object{"type": "string"}}, "required": []string{"path"}}}}}
			history := []Message{{Role: "system", Content: "test"}, {Role: "user", Content: "read"}}
			var text string
			msg, n, err := client.Stream(t.Context(), history, tools, func(delta string) { text += delta })
			if err != nil || n != 8 || msg.InputTokens != 3 || text != "ok" || len(msg.Calls) != 1 || msg.Calls[0].Function.Arguments != `{"path":"file"}` {
				t.Fatal(msg, n, err)
			}
			history = append(history, msg, Message{Role: "tool", CallID: msg.Calls[0].ID, Content: "returned-value"})
			if _, _, err := client.Stream(t.Context(), history, tools, func(string) {}); err != nil {
				t.Fatal(err)
			}
			if _, _, err := parseNative(strings.NewReader(strings.Split(tc.stream, "\n")[0]), tc.provider == "gemini", func(string) {}); err == nil {
				t.Fatal("incomplete stream accepted")
			}
		})
	}
}

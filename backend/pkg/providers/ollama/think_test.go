package ollama

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// captureTransport records the body the wrapped transport actually sent upstream.
type captureTransport struct {
	body []byte
	path string
}

func (c *captureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.path = req.URL.Path
	if req.Body != nil {
		c.body, _ = io.ReadAll(req.Body)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       http.NoBody,
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

func doPost(t *testing.T, url, body string) *captureTransport {
	t.Helper()

	capture := &captureTransport{}
	client := &http.Client{Transport: newThinkTransport(capture)}

	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("performing request: %v", err)
	}
	resp.Body.Close()

	return capture
}

func TestThinkTransport_DisablesThinkingOnChat(t *testing.T) {
	capture := doPost(t, "http://ollama:11434/api/chat", `{"model":"qwen3.5:9b","stream":false}`)

	var payload map[string]any
	if err := json.Unmarshal(capture.body, &payload); err != nil {
		t.Fatalf("upstream body is not JSON: %v (%s)", err, capture.body)
	}

	think, ok := payload["think"]
	if !ok {
		t.Fatalf("think field was not injected: %s", capture.body)
	}
	if think != false {
		t.Errorf("think = %v, want false", think)
	}
	// Unrelated fields must survive the rewrite.
	if payload["model"] != "qwen3.5:9b" {
		t.Errorf("model = %v, want qwen3.5:9b", payload["model"])
	}
}

func TestThinkTransport_PreservesExplicitThink(t *testing.T) {
	capture := doPost(t, "http://ollama:11434/api/chat", `{"model":"qwen3.5:9b","think":true}`)

	var payload map[string]any
	if err := json.Unmarshal(capture.body, &payload); err != nil {
		t.Fatalf("upstream body is not JSON: %v", err)
	}
	if payload["think"] != true {
		t.Errorf("think = %v, want true (explicit value must be preserved)", payload["think"])
	}
}

func TestThinkTransport_IgnoresNonChatEndpoints(t *testing.T) {
	const body = `{"model":"nomic-embed-text:latest","input":"hello"}`
	capture := doPost(t, "http://ollama:11434/api/embed", body)

	if string(capture.body) != body {
		t.Errorf("embed body was modified:\n got: %s\nwant: %s", capture.body, body)
	}
}

func TestThinkTransport_PassesThroughNonJSONBody(t *testing.T) {
	const body = `not json at all`
	capture := doPost(t, "http://ollama:11434/api/chat", body)

	if string(capture.body) != body {
		t.Errorf("non-JSON body was modified:\n got: %s\nwant: %s", capture.body, body)
	}
}

// The rewritten body must be internally consistent, or the server sees a truncated request.
func TestThinkTransport_SetsCorrectContentLength(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("server could not read body: %v", err)
		}
		if r.ContentLength != int64(len(received)) {
			t.Errorf("ContentLength = %d, but read %d bytes", r.ContentLength, len(received))
		}
		var payload map[string]any
		if err := json.Unmarshal(received, &payload); err != nil {
			t.Errorf("server received invalid JSON: %v (%s)", err, received)
		}
		if payload["think"] != false {
			t.Errorf("server saw think = %v, want false", payload["think"])
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := &http.Client{Transport: newThinkTransport(nil)}
	resp, err := client.Post(
		server.URL+"/api/chat",
		"application/json",
		strings.NewReader(`{"model":"qwen3.5:9b","messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("performing request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

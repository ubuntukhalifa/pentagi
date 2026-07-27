package ollama

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// thinkFieldName is the top-level field of Ollama's /api/chat request that controls whether
// the model emits a reasoning trace. Ollama accepts it for every model, including ones without
// thinking support, so it is safe to set unconditionally.
const thinkFieldName = "think"

// thinkTransport injects "think": false into outgoing Ollama chat requests.
//
// Thinking models (qwen3.5, qwq, ...) default to reasoning mode, where the trace is returned in
// the response's separate "thinking" field and "content" comes back empty once the token budget
// is spent on reasoning. Every caller here wants content (and tool calls), so a reasoning trace
// is pure cost: requests routinely exceed HTTP_CLIENT_TIMEOUT without producing usable output.
//
// The langchaingo Ollama client builds api.ChatRequest without the Think field and offers no
// pass-through for it, so the flag is applied here at the HTTP layer instead of forking the
// client. Only /api/chat bodies are touched; every other request is forwarded untouched.
type thinkTransport struct {
	base http.RoundTripper
}

// newThinkTransport wraps base so chat requests disable reasoning. A nil base means
// http.DefaultTransport, matching http.Client semantics.
func newThinkTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &thinkTransport{base: base}
}

func (t *thinkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isChatRequest(req) {
		return t.base.RoundTrip(req)
	}

	patched, err := patchThinkField(req)
	if err != nil {
		// Never fail a call over this: an unpatched request still works, it is just slower.
		return t.base.RoundTrip(req)
	}

	return t.base.RoundTrip(patched)
}

// isChatRequest reports whether req is a chat completion call carrying a JSON body.
func isChatRequest(req *http.Request) bool {
	if req == nil || req.Body == nil || req.Method != http.MethodPost {
		return false
	}
	return strings.HasSuffix(strings.TrimSuffix(req.URL.Path, "/"), "/api/chat")
}

// patchThinkField returns a clone of req whose JSON body has "think" set to false. An explicit
// value already present in the body is preserved, so a caller that opts into reasoning keeps it.
func patchThinkField(req *http.Request) (*http.Request, error) {
	body, err := io.ReadAll(req.Body)
	req.Body.Close()
	if err != nil {
		return nil, err
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		// Body is not a JSON object; restore it so the caller's request stays intact.
		req.Body = io.NopCloser(bytes.NewReader(body))
		return nil, err
	}

	if _, ok := payload[thinkFieldName]; !ok {
		payload[thinkFieldName] = false
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		req.Body = io.NopCloser(bytes.NewReader(body))
		return nil, err
	}

	clone := req.Clone(req.Context())
	clone.Body = io.NopCloser(bytes.NewReader(encoded))
	clone.ContentLength = int64(len(encoded))
	// A stale Content-Length header would contradict the new body length.
	clone.Header.Del("Content-Length")
	clone.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(encoded)), nil
	}

	return clone, nil
}

// Copyright Contributors to the KubeOpenCode project

package mockllm

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestServer_SSETextAndUsage(t *testing.T) {
	srv := NewServer()
	defer srv.Close()

	srv.Enqueue(Response{
		Content: "4",
		Usage: &Usage{
			PromptTokens:     1000,
			CompletionTokens: 200,
			ReasoningTokens:  50,
			CachedTokens:     300,
			CacheWriteTokens: 100,
		},
	})

	reqBody := `{"model":"mock-model","stream":true,"messages":[{"role":"user","content":"2+2"}]}`
	resp, err := http.Post(srv.BaseURL()+"/chat/completions", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	body := string(raw)
	for _, want := range []string{
		`"content":"4"`,
		`"finish_reason":"stop"`,
		`"prompt_tokens":1000`,
		`"completion_tokens":200`,
		`"total_tokens":1200`,
		`"cached_tokens":300`,
		`"cache_write_tokens":100`,
		`"reasoning_tokens":50`,
		`data: [DONE]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SSE response missing %s\nbody:\n%s", want, body)
		}
	}

	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Model != "mock-model" || !reqs[0].Stream {
		t.Fatalf("unexpected recorded requests: %+v", reqs)
	}
}

func TestServer_SSEToolCalls(t *testing.T) {
	srv := NewServer()
	defer srv.Close()

	srv.Enqueue(Response{
		ToolCalls: []ToolCall{
			{
				ID:        "call_1",
				Name:      "write",
				Arguments: `{"path":"hello.txt","content":"hi"}`,
			},
		},
	})

	reqBody := `{"model":"mock-model","stream":true,"messages":[{"role":"user","content":"create file"}]}`
	resp, err := http.Post(srv.BaseURL()+"/chat/completions", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(resp.Body)
	body := string(raw)
	for _, want := range []string{
		`"id":"call_1"`,
		`"name":"write"`,
		`"index":0`,
		`"finish_reason":"tool_calls"`,
		`data: [DONE]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SSE tool call response missing %s\nbody:\n%s", want, body)
		}
	}
}

func TestServer_JSONCompletion(t *testing.T) {
	srv := NewServer()
	defer srv.Close()

	srv.Enqueue(Response{
		Content: "hello",
		Usage: &Usage{
			PromptTokens:     10,
			CompletionTokens: 5,
		},
	})

	reqBody := `{"model":"mock-model","stream":false,"messages":[{"role":"user","content":"hi"}]}`
	resp, err := http.Post(srv.BaseURL()+"/chat/completions", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
			TotalTokens      int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if len(parsed.Choices) != 1 || parsed.Choices[0].Message.Content != "hello" || parsed.Choices[0].FinishReason != "stop" {
		t.Errorf("unexpected choices: %+v", parsed.Choices)
	}
	if parsed.Usage.TotalTokens != 15 {
		t.Errorf("total_tokens = %d, want 15", parsed.Usage.TotalTokens)
	}
}

func TestServer_ErrorInjectionAndReset(t *testing.T) {
	srv := NewServer()
	defer srv.Close()

	srv.Enqueue(Response{
		StatusCode: http.StatusTooManyRequests,
		ErrorBody:  `{"error":{"message":"rate limited"}}`,
	})

	resp, err := http.Post(srv.BaseURL()+"/chat/completions", "application/json", bytes.NewBufferString(`{"messages":[]}`))
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", resp.StatusCode)
	}
	if !strings.Contains(string(raw), "rate limited") {
		t.Errorf("unexpected error body: %s", string(raw))
	}

	srv.Reset()
	if got := len(srv.Requests()); got != 0 {
		t.Errorf("expected 0 requests after Reset, got %d", got)
	}
}

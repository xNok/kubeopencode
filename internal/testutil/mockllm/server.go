// Copyright Contributors to the KubeOpenCode project

// Package mockllm provides a deterministic, OpenAI-compatible HTTP mock LLM server
// for testing real OpenCode CLI and server integrations offline.
package mockllm

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

// Usage models OpenAI chat completion token usage details.
type Usage struct {
	PromptTokens     int64
	CompletionTokens int64
	ReasoningTokens  int64
	CachedTokens     int64
	CacheWriteTokens int64
}

// ToolCall represents a single assistant tool invocation.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Response defines a scripted completion response returned by the mock server.
type Response struct {
	Content      string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        *Usage
	StatusCode   int
	ErrorBody    string
	Delay        time.Duration
}

// Message captures a message sent in a chat completion request.
type Message struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
}

// RecordedRequest stores metadata and raw payload of an incoming LLM request.
type RecordedRequest struct {
	Method   string
	Path     string
	Model    string
	Stream   bool
	Messages []Message
	Tools    []json.RawMessage
	RawBody  []byte
}

// Server wraps an httptest.Server implementing a deterministic OpenAI-compatible API.
type Server struct {
	httpServer *httptest.Server

	mu       sync.Mutex
	queue    []Response
	handler  func(RecordedRequest) Response
	requests []RecordedRequest
	seq      int
}

// NewServer starts a new mock OpenAI-compatible HTTP server bound to loopback.
func NewServer() *Server {
	s := &Server{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", s.handleChatCompletions)
	mux.HandleFunc("/v1/models", s.handleModels)
	s.httpServer = httptest.NewServer(mux)
	return s
}

// Close shuts down the underlying HTTP test server.
func (s *Server) Close() {
	s.httpServer.Close()
}

// URL returns the server root URL (without /v1).
func (s *Server) URL() string {
	return s.httpServer.URL
}

// BaseURL returns the OpenAI-compatible base URL including /v1.
func (s *Server) BaseURL() string {
	return s.httpServer.URL + "/v1"
}

// Enqueue appends scripted responses to the FIFO response queue.
func (s *Server) Enqueue(responses ...Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(s.queue, responses...)
}

// SetHandler sets a fallback handler invoked when the response queue is empty.
func (s *Server) SetHandler(fn func(RecordedRequest) Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handler = fn
}

// Requests returns a copy of all recorded incoming requests.
func (s *Server) Requests() []RecordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RecordedRequest, len(s.requests))
	copy(out, s.requests)
	return out
}

// Reset clears the response queue, custom handler, and recorded requests.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = nil
	s.handler = nil
	s.requests = nil
}

func (s *Server) nextResponse(req RecordedRequest) (Response, string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.seq++
	id := fmt.Sprintf("chatcmpl-mock-%d", s.seq)
	s.requests = append(s.requests, req)

	if len(s.queue) > 0 {
		resp := s.queue[0]
		s.queue = s.queue[1:]
		return resp, id
	}
	if s.handler != nil {
		return s.handler(req), id
	}
	return Response{
		Content:      "ok",
		FinishReason: "stop",
	}, id
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data": []map[string]any{
			{
				"id":       "mock-model",
				"object":   "model",
				"created":  0,
				"owned_by": "mockllm",
			},
		},
	})
}

type chatCompletionRequest struct {
	Model    string            `json:"model"`
	Stream   bool              `json:"stream"`
	Messages []Message         `json:"messages"`
	Tools    []json.RawMessage `json:"tools"`
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	var parsed chatCompletionRequest
	if err := json.Unmarshal(body, &parsed); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}

	recorded := RecordedRequest{
		Method:   r.Method,
		Path:     r.URL.Path,
		Model:    parsed.Model,
		Stream:   parsed.Stream,
		Messages: parsed.Messages,
		Tools:    parsed.Tools,
		RawBody:  body,
	}
	resp, id := s.nextResponse(recorded)

	if resp.Delay > 0 {
		timer := time.NewTimer(resp.Delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			return
		}
	}

	if resp.StatusCode >= 400 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		if resp.ErrorBody != "" {
			_, _ = w.Write([]byte(resp.ErrorBody))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"message": "mock LLM error",
				"type":    "server_error",
			},
		})
		return
	}

	model := parsed.Model
	if model == "" {
		model = "mock-model"
	}

	if parsed.Stream {
		writeSSECompletion(w, id, model, resp)
		return
	}
	writeJSONCompletion(w, id, model, resp)
}

func buildFinishReason(resp Response) string {
	if resp.FinishReason != "" {
		return resp.FinishReason
	}
	if len(resp.ToolCalls) > 0 {
		return "tool_calls"
	}
	return "stop"
}

func buildUsagePayload(u *Usage) map[string]any {
	if u == nil {
		return nil
	}
	payload := map[string]any{
		"prompt_tokens":     u.PromptTokens,
		"completion_tokens": u.CompletionTokens,
		"total_tokens":      u.PromptTokens + u.CompletionTokens,
	}
	if u.CachedTokens > 0 || u.CacheWriteTokens > 0 {
		details := map[string]any{}
		if u.CachedTokens > 0 {
			details["cached_tokens"] = u.CachedTokens
		}
		if u.CacheWriteTokens > 0 {
			details["cache_write_tokens"] = u.CacheWriteTokens
		}
		payload["prompt_tokens_details"] = details
	}
	if u.ReasoningTokens > 0 {
		payload["completion_tokens_details"] = map[string]any{
			"reasoning_tokens": u.ReasoningTokens,
		}
	}
	return payload
}

func buildToolCallsPayload(calls []ToolCall, includeIndex bool) []map[string]any {
	out := make([]map[string]any, 0, len(calls))
	for i, tc := range calls {
		callID := tc.ID
		if callID == "" {
			callID = fmt.Sprintf("call_mock_%d", i+1)
		}
		item := map[string]any{
			"id":   callID,
			"type": "function",
			"function": map[string]any{
				"name":      tc.Name,
				"arguments": tc.Arguments,
			},
		}
		if includeIndex {
			item["index"] = i
		}
		out = append(out, item)
	}
	return out
}

func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	if flusher != nil {
		flusher.Flush()
	}
}

func writeSSECompletion(w http.ResponseWriter, id, model string, resp Response) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, _ := w.(http.Flusher)

	created := time.Now().Unix()
	delta := map[string]any{
		"role": "assistant",
	}
	if len(resp.ToolCalls) > 0 {
		delta["tool_calls"] = buildToolCallsPayload(resp.ToolCalls, true)
	} else {
		delta["content"] = resp.Content
	}

	writeSSEEvent(w, flusher, map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": created,
		"model":   model,
		"choices": []map[string]any{
			{
				"index":         0,
				"delta":         delta,
				"finish_reason": nil,
			},
		},
	})

	finishChunk := map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": created,
		"model":   model,
		"choices": []map[string]any{
			{
				"index":         0,
				"delta":         map[string]any{},
				"finish_reason": buildFinishReason(resp),
			},
		},
	}
	if usage := buildUsagePayload(resp.Usage); usage != nil {
		finishChunk["usage"] = usage
	}
	writeSSEEvent(w, flusher, finishChunk)

	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writeJSONCompletion(w http.ResponseWriter, id, model string, resp Response) {
	msg := map[string]any{
		"role": "assistant",
	}
	if len(resp.ToolCalls) > 0 {
		msg["tool_calls"] = buildToolCallsPayload(resp.ToolCalls, false)
	} else {
		msg["content"] = resp.Content
	}

	payload := map[string]any{
		"id":      id,
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{
			{
				"index":         0,
				"message":       msg,
				"finish_reason": buildFinishReason(resp),
			},
		},
	}
	if usage := buildUsagePayload(resp.Usage); usage != nil {
		payload["usage"] = usage
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

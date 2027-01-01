// Copyright Contributors to the KubeOpenCode project

package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newSession creates an OpenCodeSession for testing.
func newSession(id, title string, created int64) OpenCodeSession {
	s := OpenCodeSession{
		ID:    id,
		Title: title,
	}
	s.Time.Created = created
	s.Time.Updated = created
	return s
}

func TestFindSessionByTitle_ReturnsLatestWhenMultipleMatch(t *testing.T) {
	sessions := []OpenCodeSession{
		newSession("ses_old", "kubeopencode/default/my-task", 1000),
		newSession("ses_new", "kubeopencode/default/my-task", 2000),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sessions)
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/my-task")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil {
		t.Fatal("expected session, got nil")
	}
	if session.ID != "ses_new" {
		t.Errorf("expected latest session ses_new, got %s", session.ID)
	}
}

func TestFindSessionByTitle_ReturnsLatestRegardlessOfOrder(t *testing.T) {
	// Sessions returned in arbitrary order — should still pick latest by Created time.
	sessions := []OpenCodeSession{
		newSession("ses_newest", "kubeopencode/default/task", 3000),
		newSession("ses_oldest", "kubeopencode/default/task", 1000),
		newSession("ses_middle", "kubeopencode/default/task", 2000),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sessions)
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/task")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil {
		t.Fatal("expected session, got nil")
	}
	if session.ID != "ses_newest" {
		t.Errorf("expected latest session ses_newest, got %s", session.ID)
	}
}

func TestFindSessionByTitle_NoMatch(t *testing.T) {
	sessions := []OpenCodeSession{
		newSession("ses_1", "kubeopencode/default/other-task", 1000),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sessions)
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/my-task")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session != nil {
		t.Errorf("expected nil session for non-matching title, got %+v", session)
	}
}

func TestFindSessionByTitle_SingleMatch(t *testing.T) {
	sessions := []OpenCodeSession{
		newSession("ses_only", "kubeopencode/default/my-task/abcdef12", 1000),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sessions)
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/my-task/abcdef12")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil {
		t.Fatal("expected session, got nil")
	}
	if session.ID != "ses_only" {
		t.Errorf("expected ses_only, got %s", session.ID)
	}
}

func TestFindSessionByTitle_EmptyResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]OpenCodeSession{})
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/my-task")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session != nil {
		t.Errorf("expected nil session for empty response, got %+v", session)
	}
}

func TestFindSessionByTitle_V2Envelope(t *testing.T) {
	// OpenCode 2.x returns { "data": [...] }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/session" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": []OpenCodeSession{
				newSession("ses_v2", "kubeopencode/default/v2-task", 5000),
			},
		})
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/v2-task")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil || session.ID != "ses_v2" {
		t.Fatalf("expected ses_v2, got %+v", session)
	}
}

func TestFindSessionByTitle_LegacyFallback(t *testing.T) {
	// Server returns 404 on /api/session but 200 on /session (1.x server)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/session" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]OpenCodeSession{
				newSession("ses_v1", "kubeopencode/default/v1-task", 3000),
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := NewOpenCodeClient()
	session, err := client.FindSessionByTitle(context.Background(), srv.URL, "kubeopencode/default/v1-task")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil || session.ID != "ses_v1" {
		t.Fatalf("expected ses_v1 via fallback, got %+v", session)
	}
}

func TestGetSession_V2AndLegacy(t *testing.T) {
	t.Run("OpenCode 2.x envelope format", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/session/ses_123" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": newSession("ses_123", "task-title", 1000),
			})
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		session, err := client.GetSession(context.Background(), srv.URL, "ses_123")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if session.ID != "ses_123" {
			t.Errorf("expected ses_123, got %s", session.ID)
		}
	})

	t.Run("OpenCode 1.x legacy fallback", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/session/ses_123" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(newSession("ses_123", "task-title", 1000))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		session, err := client.GetSession(context.Background(), srv.URL, "ses_123")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if session.ID != "ses_123" {
			t.Errorf("expected ses_123, got %s", session.ID)
		}
	})
}

func TestGetSessionMessages_V2AndLegacy(t *testing.T) {
	msg := OpenCodeMessage{
		Info: OpenCodeMessageInfo{
			ID:   "msg_1",
			Role: "assistant",
			Cost: 0.05,
		},
	}
	msg.Info.Tokens.Input = 100
	msg.Info.Tokens.Output = 50

	t.Run("OpenCode 2.x envelope format", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/session/ses_1/message" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeMessage{msg},
			})
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		messages, err := client.GetSessionMessages(context.Background(), srv.URL, "ses_1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(messages) != 1 || messages[0].Info.ID != "msg_1" {
			t.Fatalf("expected 1 message msg_1, got %+v", messages)
		}
	})

	t.Run("AggregateMessageStats", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeMessage{msg},
			})
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		stats, count, err := client.AggregateMessageStats(context.Background(), srv.URL, "ses_1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if count != 1 {
			t.Errorf("expected count 1, got %d", count)
		}
		if stats.Cost != 0.05 || stats.Tokens.Input != 100 || stats.Tokens.Output != 50 {
			t.Errorf("unexpected stats: %+v", stats)
		}
	})
}

func TestGetSessionDiff_V2(t *testing.T) {
	t.Run("OpenCode 2.x file field", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/session/ses_1/diff" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []map[string]interface{}{
					{"file": "main.go", "status": "modified", "additions": 10, "deletions": 2},
				},
			})
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		got, err := client.GetSessionDiff(context.Background(), srv.URL, "ses_1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].FilePath() != "main.go" || got[0].Status != "modified" || got[0].Additions != 10 || got[0].Deletions != 2 {
			t.Errorf("expected diff for main.go, got %+v", got)
		}
	})

	t.Run("legacy path field", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/session/ses_1/diff" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeFileDiff{
					{Path: "legacy.go", Additions: 3, Deletions: 1},
				},
			})
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		got, err := client.GetSessionDiff(context.Background(), srv.URL, "ses_1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].FilePath() != "legacy.go" || got[0].Additions != 3 {
			t.Errorf("expected diff for legacy.go, got %+v", got)
		}
	})
}

func TestWithPassword_SendsBasicAuth(t *testing.T) {
	var seenUser, seenPass string
	var seenOK bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUser, seenPass, seenOK = r.BasicAuth()
		if !seenOK || seenUser != OpenCodeServerUsername || seenPass != "secret-pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/session" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]OpenCodeSession{newSession("ses_1", "title", 100)})
	}))
	defer srv.Close()

	base := NewOpenCodeClient()
	authed := base.WithPassword("secret-pw")

	session, err := authed.FindSessionByTitle(context.Background(), srv.URL, "title")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil || session.ID != "ses_1" {
		t.Errorf("expected ses_1, got %+v", session)
	}
	if !seenOK || seenUser != OpenCodeServerUsername || seenPass != "secret-pw" {
		t.Errorf("expected BasicAuth (%s, secret-pw), got (%s, %s, ok=%v)", OpenCodeServerUsername, seenUser, seenPass, seenOK)
	}
}

func TestOpenCodeSession_DirectStats(t *testing.T) {
	var nilSession *OpenCodeSession
	if nilSession.HasDirectStats() {
		t.Error("expected nil session to report HasDirectStats=false")
	}
	if nilSession.DirectStats() != nil {
		t.Error("expected nil DirectStats for nil session")
	}

	v1 := newSession("ses_v1", "t", 100)
	if v1.HasDirectStats() {
		t.Error("expected v1 session without cost/tokens to report HasDirectStats=false")
	}
	if v1.DirectStats() != nil {
		t.Error("expected nil DirectStats for v1 session")
	}

	raw := `{
		"data": {
			"id": "ses_v2",
			"title": "t",
			"cost": 0.125,
			"tokens": {
				"input": 1000,
				"output": 250,
				"reasoning": 50,
				"cache": { "read": 400, "write": 100 }
			}
		}
	}`
	v2, err := decodeSession([]byte(raw))
	if err != nil {
		t.Fatalf("decodeSession failed: %v", err)
	}
	if !v2.HasDirectStats() {
		t.Fatal("expected v2 session to report HasDirectStats=true")
	}
	stats := v2.DirectStats()
	if stats == nil {
		t.Fatal("expected non-nil DirectStats")
	}
	if stats.Cost != 0.125 {
		t.Errorf("Cost = %v, want 0.125", stats.Cost)
	}
	if stats.Tokens.Input != 1000 || stats.Tokens.Output != 250 || stats.Tokens.Reasoning != 50 || stats.Tokens.Cache != 500 {
		t.Errorf("unexpected token counts: %+v", stats.Tokens)
	}

	costOnly := newSession("ses_cost", "t", 100)
	c := 0.05
	costOnly.Cost = &c
	if !costOnly.HasDirectStats() {
		t.Fatal("expected cost-only session to report HasDirectStats=true")
	}
	if got := costOnly.DirectStats(); got == nil || got.Cost != 0.05 || got.Tokens.Input != 0 {
		t.Errorf("unexpected cost-only DirectStats: %+v", got)
	}

	tokensOnly := newSession("ses_tok", "t", 100)
	tokensOnly.Tokens = &struct {
		Input     int64              `json:"input"`
		Output    int64              `json:"output"`
		Reasoning int64              `json:"reasoning"`
		Cache     OpenCodeCacheUsage `json:"cache"`
	}{
		Input:  42,
		Output: 8,
	}
	if !tokensOnly.HasDirectStats() {
		t.Fatal("expected tokens-only session to report HasDirectStats=true")
	}
	if got := tokensOnly.DirectStats(); got == nil || got.Cost != 0 || got.Tokens.Input != 42 || got.Tokens.Output != 8 {
		t.Errorf("unexpected tokens-only DirectStats: %+v", got)
	}
}

func TestOpenCodeClient_BoundedResponse(t *testing.T) {
	t.Run("exact limit succeeds", func(t *testing.T) {
		got, err := readBoundedBody(strings.NewReader(strings.Repeat("a", 64)), 64)
		if err != nil {
			t.Fatalf("expected exact limit to succeed, got: %v", err)
		}
		if len(got) != 64 {
			t.Errorf("len = %d, want 64", len(got))
		}
	})

	t.Run("limit plus one fails", func(t *testing.T) {
		_, err := readBoundedBody(strings.NewReader(strings.Repeat("a", 65)), 64)
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed size") {
			t.Fatalf("expected size error for limit+1, got: %v", err)
		}
	})

	t.Run("non-positive limit uses default", func(t *testing.T) {
		got, err := readBoundedBody(strings.NewReader("hello"), 0)
		if err != nil || string(got) != "hello" {
			t.Fatalf("expected default limit to read hello, got %q (err=%v)", string(got), err)
		}
	})

	t.Run("oversized primary response fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(strings.Repeat("x", 128)))
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		client.maxResponseBytes = 64

		_, err := client.getWithFallback(context.Background(), srv.URL+"/api/session", "")
		if err == nil {
			t.Fatal("expected error for oversized response, got nil")
		}
		if !strings.Contains(err.Error(), "exceeds maximum allowed size") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("oversized legacy fallback response fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/session" {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(strings.Repeat("y", 128)))
		}))
		defer srv.Close()

		client := NewOpenCodeClient()
		client.maxResponseBytes = 64

		_, err := client.getWithFallback(context.Background(), srv.URL+"/api/session", srv.URL+"/session")
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed size") {
			t.Fatalf("expected oversized legacy response error, got: %v", err)
		}
	})

	t.Run("WithPassword preserves maxResponseBytes", func(t *testing.T) {
		base := NewOpenCodeClient()
		base.maxResponseBytes = 42
		authed := base.WithPassword("pw")
		if authed.maxResponseBytes != 42 {
			t.Errorf("WithPassword maxResponseBytes = %d, want 42", authed.maxResponseBytes)
		}
	})
}

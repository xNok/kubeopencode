// Copyright Contributors to the KubeOpenCode project

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTaskSubmitBasicAuth(t *testing.T) {
	t.Setenv("OPENCODE_PASSWORD", "submit-secret")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "opencode" || pass != "submit-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		switch r.URL.Path {
		case "/api/session":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"id":"ses_123"}}`))
		case "/api/session/ses_123/prompt":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := srv.Client()

	sessionID, err := createSession(client, srv.URL)
	if err != nil {
		t.Fatalf("createSession failed: %v", err)
	}
	if sessionID != "ses_123" {
		t.Errorf("sessionID = %q, want %q", sessionID, "ses_123")
	}

	if err := submitPrompt(client, srv.URL, sessionID, "hello"); err != nil {
		t.Fatalf("submitPrompt failed: %v", err)
	}
}

// Copyright Contributors to the KubeOpenCode project

package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	kubeopenv1alpha1 "github.com/kubeopencode/kubeopencode/api/v1alpha1"
)

func counterValue(t *testing.T, c prometheus.Counter) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatalf("failed to read counter metric: %v", err)
	}
	return m.GetCounter().GetValue()
}

func TestResolveSessionInfo_V2ZeroScan(t *testing.T) {
	const (
		ns        = "ns-v2-zeroscan"
		agentName = "agent-v2-zeroscan"
		title     = "kubeopencode/ns-v2-zeroscan/task-1/12345678"
	)

	var messageEndpointCalled bool
	var diffEndpointCalled bool

	cost := 0.25
	v2Session := OpenCodeSession{
		ID:    "ses_v2",
		Title: title,
		Cost:  &cost,
		Tokens: &struct {
			Input     int64              `json:"input"`
			Output    int64              `json:"output"`
			Reasoning int64              `json:"reasoning"`
			Cache     OpenCodeCacheUsage `json:"cache"`
		}{
			Input:     500,
			Output:    120,
			Reasoning: 30,
			Cache:     OpenCodeCacheUsage{Read: 200, Write: 50},
		},
	}
	v2Session.Time.Created = 1000

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeSession{v2Session},
			})
		case "/api/session/ses_v2/diff":
			diffEndpointCalled = true
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeFileDiff{
					{Path: "a.go", Additions: 10, Deletions: 3},
					{Path: "b.go", Additions: 5, Deletions: 2},
				},
			})
		case "/api/session/ses_v2/message", "/session/ses_v2/message":
			messageEndpointCalled = true
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = kubeopenv1alpha1.AddToScheme(s)

	agent := &kubeopenv1alpha1.Agent{
		ObjectMeta: metav1.ObjectMeta{Name: agentName, Namespace: ns},
		Spec:       kubeopenv1alpha1.AgentSpec{WorkspaceDir: "/workspace"},
		Status:     kubeopenv1alpha1.AgentStatus{Ready: true, URL: srv.URL},
	}
	c := fake.NewClientBuilder().WithScheme(s).WithObjects(agent).WithStatusSubresource(agent).Build()

	r := &TaskReconciler{
		Client:   c,
		Scheme:   s,
		ocClient: NewOpenCodeClient(),
	}

	task := &kubeopenv1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-1", Namespace: ns},
		Status: kubeopenv1alpha1.TaskExecutionStatus{
			AgentRef: &kubeopenv1alpha1.AgentReference{Name: agentName},
			Session:  &kubeopenv1alpha1.SessionInfo{Title: title},
		},
	}

	costBefore := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName))
	inputBefore := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "input"))
	outputBefore := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "output"))
	reasoningBefore := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "reasoning"))
	cacheBefore := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "cache"))

	r.resolveSessionInfo(context.Background(), task)

	if messageEndpointCalled {
		t.Fatal("expected zero-scan path not to call /message endpoint on OpenCode 2.x")
	}
	if !diffEndpointCalled {
		t.Error("expected lightweight /diff endpoint to be called when session.Summary is nil")
	}
	if task.Status.Session.ID != "ses_v2" {
		t.Fatalf("Session.ID = %q, want ses_v2", task.Status.Session.ID)
	}
	sum := task.Status.Session.Summary
	if sum == nil {
		t.Fatal("expected Session.Summary to be populated")
	}
	if sum.Cost != "0.250000" {
		t.Errorf("Summary.Cost = %q, want 0.250000", sum.Cost)
	}
	if sum.TokenUsage == nil || sum.TokenUsage.Input != 500 || sum.TokenUsage.Output != 120 ||
		sum.TokenUsage.Reasoning != 30 || sum.TokenUsage.Cache != 250 {
		t.Errorf("unexpected TokenUsage: %+v", sum.TokenUsage)
	}
	if sum.FilesChanged != 2 || sum.Additions != 15 || sum.Deletions != 5 {
		t.Errorf("unexpected diff summary: files=%d add=%d del=%d", sum.FilesChanged, sum.Additions, sum.Deletions)
	}

	costDelta := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName)) - costBefore
	inputDelta := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "input")) - inputBefore
	outputDelta := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "output")) - outputBefore
	reasoningDelta := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "reasoning")) - reasoningBefore
	cacheDelta := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "cache")) - cacheBefore
	if costDelta != 0.25 {
		t.Errorf("TaskCostDollarsTotal delta = %v, want 0.25", costDelta)
	}
	if inputDelta != 500 {
		t.Errorf("TaskTokensTotal(input) delta = %v, want 500", inputDelta)
	}
	if outputDelta != 120 {
		t.Errorf("TaskTokensTotal(output) delta = %v, want 120", outputDelta)
	}
	if reasoningDelta != 30 {
		t.Errorf("TaskTokensTotal(reasoning) delta = %v, want 30", reasoningDelta)
	}
	if cacheDelta != 250 {
		t.Errorf("TaskTokensTotal(cache) delta = %v, want 250", cacheDelta)
	}

	// Re-reconcile when Summary is already populated must not double-count metrics.
	r.resolveSessionInfo(context.Background(), task)
	if got := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName)) - costBefore; got != 0.25 {
		t.Errorf("expected no metric double-counting on repeat reconcile, got delta %v", got)
	}
}

func TestResolveSessionInfo_V1Fallback(t *testing.T) {
	const (
		ns        = "ns-v1-fallback"
		agentName = "agent-v1-fallback"
		title     = "kubeopencode/ns-v1-fallback/task-1/12345678"
	)

	var messageEndpointCalled bool
	v1Session := newSession("ses_v1", title, 1000)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session", "/api/session/ses_v1/message", "/api/session/ses_v1/diff", "/session/ses_v1/diff":
			http.NotFound(w, r)
		case "/session":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]OpenCodeSession{v1Session})
		case "/session/ses_v1/message":
			messageEndpointCalled = true
			msg := OpenCodeMessage{
				Info: OpenCodeMessageInfo{
					ID:   "msg_1",
					Role: "assistant",
					Cost: 0.04,
				},
			}
			msg.Info.Tokens.Input = 80
			msg.Info.Tokens.Output = 20
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]OpenCodeMessage{msg})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = kubeopenv1alpha1.AddToScheme(s)

	agent := &kubeopenv1alpha1.Agent{
		ObjectMeta: metav1.ObjectMeta{Name: agentName, Namespace: ns},
		Spec:       kubeopenv1alpha1.AgentSpec{WorkspaceDir: "/workspace"},
		Status:     kubeopenv1alpha1.AgentStatus{Ready: true, URL: srv.URL},
	}
	c := fake.NewClientBuilder().WithScheme(s).WithObjects(agent).WithStatusSubresource(agent).Build()

	r := &TaskReconciler{
		Client:   c,
		Scheme:   s,
		ocClient: NewOpenCodeClient(),
	}

	task := &kubeopenv1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-1", Namespace: ns},
		Status: kubeopenv1alpha1.TaskExecutionStatus{
			AgentRef: &kubeopenv1alpha1.AgentReference{Name: agentName},
			Session:  &kubeopenv1alpha1.SessionInfo{Title: title},
		},
	}

	r.resolveSessionInfo(context.Background(), task)

	if !messageEndpointCalled {
		t.Fatal("expected OpenCode 1.x fallback to call /session/:id/message")
	}
	if task.Status.Session.Summary == nil || task.Status.Session.Summary.Cost != "0.040000" || task.Status.Session.Summary.MessageCount != 1 {
		t.Errorf("unexpected v1 fallback summary: %+v", task.Status.Session.Summary)
	}
}

func TestResolveSessionInfo_V2InlineSummarySkipsDiff(t *testing.T) {
	const (
		ns        = "ns-v2-inline-summary"
		agentName = "agent-v2-inline-summary"
		title     = "kubeopencode/ns-v2-inline-summary/task-1/11111111"
	)

	var diffCalled, messageCalled bool
	cost := 0.12
	v2Session := OpenCodeSession{
		ID:    "ses_inline",
		Title: title,
		Cost:  &cost,
		Summary: &struct {
			Additions int32 `json:"additions"`
			Deletions int32 `json:"deletions"`
			Files     int32 `json:"files"`
		}{
			Files:     3,
			Additions: 40,
			Deletions: 12,
		},
	}
	v2Session.Time.Created = 1000

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeSession{v2Session},
			})
		case "/api/session/ses_inline/diff", "/session/ses_inline/diff":
			diffCalled = true
			w.WriteHeader(http.StatusInternalServerError)
		case "/api/session/ses_inline/message", "/session/ses_inline/message":
			messageCalled = true
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = kubeopenv1alpha1.AddToScheme(s)

	agent := &kubeopenv1alpha1.Agent{
		ObjectMeta: metav1.ObjectMeta{Name: agentName, Namespace: ns},
		Spec:       kubeopenv1alpha1.AgentSpec{WorkspaceDir: "/workspace"},
		Status:     kubeopenv1alpha1.AgentStatus{Ready: true, URL: srv.URL},
	}
	c := fake.NewClientBuilder().WithScheme(s).WithObjects(agent).WithStatusSubresource(agent).Build()

	r := &TaskReconciler{
		Client:   c,
		Scheme:   s,
		ocClient: NewOpenCodeClient(),
	}

	task := &kubeopenv1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-1", Namespace: ns},
		Status: kubeopenv1alpha1.TaskExecutionStatus{
			AgentRef: &kubeopenv1alpha1.AgentReference{Name: agentName},
			Session:  &kubeopenv1alpha1.SessionInfo{Title: title},
		},
	}

	r.resolveSessionInfo(context.Background(), task)

	if diffCalled {
		t.Error("expected /diff not to be called when session.Summary is already populated")
	}
	if messageCalled {
		t.Error("expected /message not to be called on OpenCode 2.x")
	}
	sum := task.Status.Session.Summary
	if sum == nil || sum.FilesChanged != 3 || sum.Additions != 40 || sum.Deletions != 12 {
		t.Errorf("unexpected inline summary: %+v", sum)
	}
	if sum.Cost != "0.120000" {
		t.Errorf("Summary.Cost = %q, want 0.120000", sum.Cost)
	}
}

func TestResolveSessionInfo_V2DiffErrorDegradesGracefully(t *testing.T) {
	const (
		ns        = "ns-v2-diff-err"
		agentName = "agent-v2-diff-err"
		title     = "kubeopencode/ns-v2-diff-err/task-1/22222222"
	)

	cost := 0.08
	v2Session := OpenCodeSession{
		ID:    "ses_differr",
		Title: title,
		Cost:  &cost,
		Tokens: &struct {
			Input     int64              `json:"input"`
			Output    int64              `json:"output"`
			Reasoning int64              `json:"reasoning"`
			Cache     OpenCodeCacheUsage `json:"cache"`
		}{
			Input:  100,
			Output: 25,
		},
	}
	v2Session.Time.Created = 1000

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []OpenCodeSession{v2Session},
			})
		case "/api/session/ses_differr/diff":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = kubeopenv1alpha1.AddToScheme(s)

	agent := &kubeopenv1alpha1.Agent{
		ObjectMeta: metav1.ObjectMeta{Name: agentName, Namespace: ns},
		Spec:       kubeopenv1alpha1.AgentSpec{WorkspaceDir: "/workspace"},
		Status:     kubeopenv1alpha1.AgentStatus{Ready: true, URL: srv.URL},
	}
	c := fake.NewClientBuilder().WithScheme(s).WithObjects(agent).WithStatusSubresource(agent).Build()

	r := &TaskReconciler{
		Client:   c,
		Scheme:   s,
		ocClient: NewOpenCodeClient(),
	}

	task := &kubeopenv1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-1", Namespace: ns},
		Status: kubeopenv1alpha1.TaskExecutionStatus{
			AgentRef: &kubeopenv1alpha1.AgentReference{Name: agentName},
			Session:  &kubeopenv1alpha1.SessionInfo{Title: title},
		},
	}

	costBefore := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName))
	inputBefore := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "input"))

	r.resolveSessionInfo(context.Background(), task)

	sum := task.Status.Session.Summary
	if sum == nil || sum.Cost != "0.080000" || sum.TokenUsage == nil || sum.TokenUsage.Input != 100 || sum.TokenUsage.Output != 25 {
		t.Fatalf("expected cost/tokens preserved when /diff fails, got %+v", sum)
	}
	if sum.FilesChanged != 0 || sum.Additions != 0 || sum.Deletions != 0 {
		t.Errorf("expected zero diff counts when /diff fails, got %+v", sum)
	}
	if got := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName)) - costBefore; got != 0.08 {
		t.Errorf("TaskCostDollarsTotal delta = %v, want 0.08", got)
	}
	if got := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "input")) - inputBefore; got != 100 {
		t.Errorf("TaskTokensTotal(input) delta = %v, want 100", got)
	}
}

// Copyright Contributors to the KubeOpenCode project

//go:build opencode_integration

package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	kubeopenv1alpha1 "github.com/kubeopencode/kubeopencode/api/v1alpha1"
	"github.com/kubeopencode/kubeopencode/internal/testutil/mockllm"
	"github.com/kubeopencode/kubeopencode/internal/testutil/opencodeharness"
)

func newSpyProxy(t *testing.T, target string) (*httptest.Server, func() []string) {
	t.Helper()

	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse target URL %q: %v", target, err)
	}

	var (
		mu    sync.Mutex
		paths []string
	)
	proxy := httputil.NewSingleHostReverseProxy(parsed)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := make([]string, len(paths))
		copy(out, paths)
		return out
	}
}

func newHarnessReconciler(t *testing.T, ns, agentName, agentURL, password string) *TaskReconciler {
	t.Helper()

	s := runtime.NewScheme()
	if err := corev1.AddToScheme(s); err != nil {
		t.Fatalf("add corev1 scheme: %v", err)
	}
	if err := kubeopenv1alpha1.AddToScheme(s); err != nil {
		t.Fatalf("add kubeopencode scheme: %v", err)
	}

	agent := &kubeopenv1alpha1.Agent{
		ObjectMeta: metav1.ObjectMeta{Name: agentName, Namespace: ns},
		Spec:       kubeopenv1alpha1.AgentSpec{WorkspaceDir: "/workspace"},
		Status:     kubeopenv1alpha1.AgentStatus{Ready: true, URL: agentURL},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ServerAuthSecretName(agentName),
			Namespace: ns,
		},
		Data: map[string][]byte{
			ServerAuthPasswordKey: []byte(password),
		},
	}

	c := fake.NewClientBuilder().
		WithScheme(s).
		WithObjects(agent, secret).
		WithStatusSubresource(agent).
		Build()

	return &TaskReconciler{
		Client:   c,
		Scheme:   s,
		ocClient: NewOpenCodeClient(),
	}
}

func assertNoMessageEndpointCalled(t *testing.T, paths []string) {
	t.Helper()
	for _, p := range paths {
		if strings.HasSuffix(p, "/message") {
			t.Fatalf("expected zero-scan path not to call %s; recorded paths: %v", p, paths)
		}
	}
}

func TestOpenCodeHarness_AuthEnforcement(t *testing.T) {
	h := opencodeharness.Start(t, opencodeharness.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	unauth := NewOpenCodeClient()
	if _, err := unauth.FindSessionByTitle(ctx, h.ServerURL, "kubeopencode/auth/check"); err == nil {
		t.Fatal("expected unauthenticated FindSessionByTitle to fail with 401")
	}

	authed := NewOpenCodeClient().WithPassword(h.Password)
	sess, err := authed.FindSessionByTitle(ctx, h.ServerURL, "kubeopencode/auth/check")
	if err != nil {
		t.Fatalf("expected authenticated FindSessionByTitle to succeed, got: %v", err)
	}
	if sess != nil {
		t.Errorf("expected nil session for unknown title, got %+v", sess)
	}
}

func TestOpenCodeHarness_ZeroScanTelemetryAndMetrics(t *testing.T) {
	h := opencodeharness.Start(t, opencodeharness.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	const (
		ns        = "ns-harness-zeroscan"
		agentName = "agent-harness-zeroscan"
		title     = "kubeopencode/ns-harness-zeroscan/task-1/12345678"
	)

	h.MockLLM.Enqueue(mockllm.Response{
		Content: "4",
		Usage: &mockllm.Usage{
			PromptTokens:     1000,
			CompletionTokens: 200,
			ReasoningTokens:  50,
			CachedTokens:     300,
			CacheWriteTokens: 100,
		},
	})

	out, err := h.RunTask(ctx, title, "What is 2 + 2? Reply with just the number.")
	if err != nil {
		t.Fatalf("RunTask failed: %v\noutput:\n%s", err, out)
	}

	spy, recordedPaths := newSpyProxy(t, h.ServerURL)
	r := newHarnessReconciler(t, ns, agentName, spy.URL, h.Password)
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

	r.resolveSessionInfo(ctx, task)

	paths := recordedPaths()
	var sawSessionList bool
	for _, p := range paths {
		if p == "/api/session" {
			sawSessionList = true
		}
	}
	if !sawSessionList {
		t.Errorf("expected /api/session to be called, got paths: %v", paths)
	}
	assertNoMessageEndpointCalled(t, paths)

	if task.Status.Session.ID == "" {
		t.Fatalf("expected resolved Session.ID, got empty (paths=%v)", paths)
	}
	sum := task.Status.Session.Summary
	if sum == nil {
		t.Fatalf("expected Session.Summary to be populated (sessionID=%s, paths=%v)", task.Status.Session.ID, paths)
	}
	if sum.TokenUsage == nil {
		t.Fatalf("expected TokenUsage to be populated, got summary=%+v", sum)
	}
	if sum.TokenUsage.Input <= 0 || sum.TokenUsage.Output <= 0 {
		t.Errorf("expected positive input/output tokens, got %+v", sum.TokenUsage)
	}
	if sum.TokenUsage.Reasoning != 50 {
		t.Errorf("TokenUsage.Reasoning = %d, want 50", sum.TokenUsage.Reasoning)
	}
	if sum.TokenUsage.Cache != 400 {
		t.Errorf("TokenUsage.Cache = %d, want 400 (300 read + 100 write)", sum.TokenUsage.Cache)
	}
	parsedCost, err := strconv.ParseFloat(sum.Cost, 64)
	if err != nil || parsedCost <= 0 {
		t.Fatalf("expected positive cost string, got %q (err=%v)", sum.Cost, err)
	}

	costDelta := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName)) - costBefore
	if costDelta != parsedCost {
		t.Errorf("TaskCostDollarsTotal delta = %v, want %v", costDelta, parsedCost)
	}
	if got := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "input")) - inputBefore; got != float64(sum.TokenUsage.Input) {
		t.Errorf("TaskTokensTotal(input) delta = %v, want %d", got, sum.TokenUsage.Input)
	}
	if got := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "output")) - outputBefore; got != float64(sum.TokenUsage.Output) {
		t.Errorf("TaskTokensTotal(output) delta = %v, want %d", got, sum.TokenUsage.Output)
	}
	if got := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "reasoning")) - reasoningBefore; got != float64(sum.TokenUsage.Reasoning) {
		t.Errorf("TaskTokensTotal(reasoning) delta = %v, want %d", got, sum.TokenUsage.Reasoning)
	}
	if got := counterValue(t, TaskTokensTotal.WithLabelValues(ns, agentName, "cache")) - cacheBefore; got != float64(sum.TokenUsage.Cache) {
		t.Errorf("TaskTokensTotal(cache) delta = %v, want %d", got, sum.TokenUsage.Cache)
	}

	// Repeat reconcile must not double-count cost or token counters.
	r.resolveSessionInfo(ctx, task)
	if got := counterValue(t, TaskCostDollarsTotal.WithLabelValues(ns, agentName)) - costBefore; got != parsedCost {
		t.Errorf("expected no cost double-counting on repeat reconcile, got delta %v (want %v)", got, parsedCost)
	}
}

func TestOpenCodeHarness_ToolCallAndSessionDiff(t *testing.T) {
	h := opencodeharness.Start(t, opencodeharness.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	const (
		ns        = "ns-harness-diff"
		agentName = "agent-harness-diff"
		title     = "kubeopencode/ns-harness-diff/task-diff/87654321"
	)

	h.MockLLM.Enqueue(
		mockllm.Response{
			ToolCalls: []mockllm.ToolCall{
				{
					ID:        "call_write_1",
					Name:      "write",
					Arguments: `{"path":"hello.txt","content":"line1\nline2\nline3\n"}`,
				},
			},
			Usage: &mockllm.Usage{
				PromptTokens:     500,
				CompletionTokens: 50,
			},
		},
		mockllm.Response{
			Content: "Created hello.txt",
			Usage: &mockllm.Usage{
				PromptTokens:     600,
				CompletionTokens: 40,
			},
		},
	)

	out, err := h.RunTask(ctx, title, "Create hello.txt with 3 lines")
	if err != nil {
		t.Fatalf("RunTask failed: %v\noutput:\n%s", err, out)
	}

	helloPath := filepath.Join(h.WorkspaceDir, "hello.txt")
	content, err := os.ReadFile(helloPath)
	if err != nil {
		t.Fatalf("expected %s to be created by OpenCode write tool: %v\noutput:\n%s", helloPath, err, out)
	}
	if string(content) != "line1\nline2\nline3\n" {
		t.Fatalf("hello.txt content = %q, want %q", string(content), "line1\nline2\nline3\n")
	}

	spy, recordedPaths := newSpyProxy(t, h.ServerURL)
	r := newHarnessReconciler(t, ns, agentName, spy.URL, h.Password)
	task := &kubeopenv1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task-diff", Namespace: ns},
		Status: kubeopenv1alpha1.TaskExecutionStatus{
			AgentRef: &kubeopenv1alpha1.AgentReference{Name: agentName},
			Session:  &kubeopenv1alpha1.SessionInfo{Title: title},
		},
	}

	r.resolveSessionInfo(ctx, task)

	paths := recordedPaths()
	assertNoMessageEndpointCalled(t, paths)

	if task.Status.Session.ID == "" {
		t.Fatalf("expected resolved Session.ID, got empty (paths=%v)", paths)
	}
	if task.Status.Session.Summary == nil {
		t.Fatalf("expected Session.Summary to be populated (paths=%v)", paths)
	}

	ocClient := NewOpenCodeClient().WithPassword(h.Password)
	diffs, err := ocClient.GetSessionDiff(ctx, h.ServerURL, task.Status.Session.ID)
	if err != nil {
		t.Fatalf("GetSessionDiff failed: %v", err)
	}

	var foundHello bool
	for _, d := range diffs {
		if strings.HasSuffix(d.FilePath(), "hello.txt") {
			foundHello = true
			if d.Additions < 3 {
				t.Errorf("expected hello.txt additions >= 3, got %+v", d)
			}
		}
	}
	if !foundHello {
		t.Errorf("expected diff entry for hello.txt, got %+v", diffs)
	}
	if task.Status.Session.Summary.FilesChanged < 1 || task.Status.Session.Summary.Additions < 3 {
		t.Errorf("expected Summary FilesChanged>=1 Additions>=3, got %+v", task.Status.Session.Summary)
	}
}

func TestOpenCodeHarness_BoundedResponse(t *testing.T) {
	h := opencodeharness.Start(t, opencodeharness.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	ocClient := NewOpenCodeClient().WithPassword(h.Password)
	ocClient.maxResponseBytes = 32

	_, err := ocClient.FindSessionByTitle(ctx, h.ServerURL, "kubeopencode/bounded/check")
	if err == nil {
		t.Fatal("expected error for bounded response against live OpenCode server, got nil")
	}
	if !strings.Contains(err.Error(), "exceeds maximum allowed size") {
		t.Errorf("unexpected error: %v", err)
	}
}

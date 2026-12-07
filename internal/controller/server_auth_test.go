// Copyright Contributors to the KubeOpenCode project

package controller

import (
	"context"
	"encoding/base64"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	kubeopenv1alpha1 "github.com/kubeopencode/kubeopencode/api/v1alpha1"
)

func newServerAuthTestScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	_ = kubeopenv1alpha1.AddToScheme(s)
	return s
}

func TestServerAuthSecretName(t *testing.T) {
	if got := ServerAuthSecretName("my-agent"); got != "my-agent-server-auth" {
		t.Errorf("ServerAuthSecretName() = %q, want %q", got, "my-agent-server-auth")
	}
}

func TestOpenCodeBasicAuthHeader(t *testing.T) {
	if got := OpenCodeBasicAuthHeader(""); got != "" {
		t.Errorf("OpenCodeBasicAuthHeader(\"\") = %q, want empty", got)
	}

	got := OpenCodeBasicAuthHeader("secret-pass")
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("opencode:secret-pass"))
	if got != want {
		t.Errorf("OpenCodeBasicAuthHeader() = %q, want %q", got, want)
	}
}

func TestReconcileServerAuthSecret_CreatesAndIsIdempotent(t *testing.T) {
	s := newServerAuthTestScheme()
	agent := &kubeopenv1alpha1.Agent{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-agent",
			Namespace: "default",
			UID:       "agent-uid-123",
		},
		Spec: kubeopenv1alpha1.AgentSpec{WorkspaceDir: "/workspace"},
	}

	c := fake.NewClientBuilder().WithScheme(s).WithObjects(agent).Build()
	r := &AgentReconciler{Client: c, Scheme: s}

	ctx := context.Background()
	if err := r.reconcileServerAuthSecret(ctx, agent); err != nil {
		t.Fatalf("first reconcileServerAuthSecret failed: %v", err)
	}

	var secret corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "default", Name: "test-agent-server-auth"}, &secret); err != nil {
		t.Fatalf("expected server-auth secret to be created: %v", err)
	}

	firstPassword := string(secret.Data[ServerAuthPasswordKey])
	if len(firstPassword) == 0 {
		t.Fatal("expected non-empty generated password")
	}
	if len(secret.OwnerReferences) != 1 || secret.OwnerReferences[0].Name != "test-agent" {
		t.Errorf("expected owner reference to test-agent, got %+v", secret.OwnerReferences)
	}

	// Second call must be idempotent and never rotate the existing password.
	if err := r.reconcileServerAuthSecret(ctx, agent); err != nil {
		t.Fatalf("second reconcileServerAuthSecret failed: %v", err)
	}

	var secretAfter corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "default", Name: "test-agent-server-auth"}, &secretAfter); err != nil {
		t.Fatalf("failed to re-fetch secret: %v", err)
	}
	if got := string(secretAfter.Data[ServerAuthPasswordKey]); got != firstPassword {
		t.Errorf("password rotated unexpectedly: got %q, want %q", got, firstPassword)
	}
}

func TestGetAgentServerPassword(t *testing.T) {
	s := newServerAuthTestScheme()
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-agent-server-auth",
			Namespace: "ns1",
		},
		Data: map[string][]byte{
			ServerAuthPasswordKey: []byte("pw-123"),
		},
	}

	c := fake.NewClientBuilder().WithScheme(s).WithObjects(secret).Build()
	ctx := context.Background()

	if got := GetAgentServerPassword(ctx, c, "ns1", "my-agent"); got != "pw-123" {
		t.Errorf("GetAgentServerPassword() = %q, want %q", got, "pw-123")
	}
	if got := GetAgentServerPassword(ctx, c, "ns1", "missing-agent"); got != "" {
		t.Errorf("GetAgentServerPassword() for missing agent = %q, want empty", got)
	}
	if got := GetAgentServerPassword(ctx, nil, "ns1", "my-agent"); got != "" {
		t.Errorf("GetAgentServerPassword() with nil client = %q, want empty", got)
	}
}

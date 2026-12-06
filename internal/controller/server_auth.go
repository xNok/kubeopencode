// Copyright Contributors to the KubeOpenCode project

package controller

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	kubeopenv1alpha1 "github.com/kubeopencode/kubeopencode/api/v1alpha1"
)

const (
	// ServerAuthSecretSuffix is appended to the Agent name to form the server auth Secret name.
	ServerAuthSecretSuffix = "-server-auth" //nolint:gosec // Not a credential, it's a Secret name suffix

	// ServerAuthPasswordKey is the key in the server auth Secret that stores the OpenCode password.
	ServerAuthPasswordKey = "password" //nolint:gosec // Not a credential, it's a Secret data key

	// ServerAuthPasswordLength is the number of random bytes used to generate the server password.
	ServerAuthPasswordLength = 32

	// OpenCodePasswordEnvVar is the environment variable used by OpenCode 2.x for server HTTP Basic Auth.
	OpenCodePasswordEnvVar = "OPENCODE_PASSWORD" //nolint:gosec // Not a credential, it's an env var name

	// OpenCodeServerUsername is the hardcoded HTTP Basic Auth username used by OpenCode servers.
	OpenCodeServerUsername = "opencode"
)

// ServerAuthSecretName returns the Secret name storing the OpenCode server password for an Agent.
func ServerAuthSecretName(agentName string) string {
	return agentName + ServerAuthSecretSuffix
}

// OpenCodeBasicAuthHeader returns the HTTP Basic Authorization header value for OpenCode server auth.
// Returns an empty string if password is empty.
func OpenCodeBasicAuthHeader(password string) string {
	if password == "" {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(OpenCodeServerUsername + ":" + password))
	return "Basic " + encoded
}

// GetAgentServerPassword fetches the OpenCode server password from the Agent's server-auth Secret.
// Returns an empty string if the Secret does not exist or cannot be read.
func GetAgentServerPassword(ctx context.Context, c client.Client, namespace, agentName string) string {
	if c == nil || namespace == "" || agentName == "" {
		return ""
	}
	var secret corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{
		Namespace: namespace,
		Name:      ServerAuthSecretName(agentName),
	}, &secret); err != nil {
		return ""
	}
	return string(secret.Data[ServerAuthPasswordKey])
}

// buildServerAuthPasswordEnvVar builds the OPENCODE_PASSWORD EnvVar referencing the Agent's server-auth Secret.
func buildServerAuthPasswordEnvVar(agentName string) corev1.EnvVar {
	return corev1.EnvVar{
		Name: OpenCodePasswordEnvVar,
		ValueFrom: &corev1.EnvVarSource{
			SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{
					Name: ServerAuthSecretName(agentName),
				},
				Key:      ServerAuthPasswordKey,
				Optional: boolPtr(true),
			},
		},
	}
}

// generateRandomToken generates a cryptographically random token of numBytes encoded as base64url.
func generateRandomToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// reconcileServerAuthSecret ensures a per-Agent Secret exists with a randomly generated
// OpenCode server password. It is idempotent and never rotates an existing password.
func (r *AgentReconciler) reconcileServerAuthSecret(ctx context.Context, agent *kubeopenv1alpha1.Agent) error {
	logger := log.FromContext(ctx)
	secretName := ServerAuthSecretName(agent.Name)

	var existing corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: agent.Namespace, Name: secretName}, &existing)
	if err == nil {
		if len(existing.Data[ServerAuthPasswordKey]) > 0 {
			return nil
		}
		// Existing secret is missing the password key — populate it without rotating if absent.
		password, genErr := generateRandomToken(ServerAuthPasswordLength)
		if genErr != nil {
			return fmt.Errorf("failed to generate server auth password: %w", genErr)
		}
		if existing.Data == nil {
			existing.Data = make(map[string][]byte)
		}
		existing.Data[ServerAuthPasswordKey] = []byte(password)
		if err := r.Update(ctx, &existing); err != nil {
			return fmt.Errorf("failed to update server auth Secret: %w", err)
		}
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return fmt.Errorf("failed to get server auth Secret: %w", err)
	}

	password, genErr := generateRandomToken(ServerAuthPasswordLength)
	if genErr != nil {
		return fmt.Errorf("failed to generate server auth password: %w", genErr)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretName,
			Namespace: agent.Namespace,
			Labels:    getServerLabels(agent.Name),
		},
		Data: map[string][]byte{
			ServerAuthPasswordKey: []byte(password),
		},
	}

	if err := controllerutil.SetControllerReference(agent, secret, r.Scheme); err != nil {
		return fmt.Errorf("failed to set owner reference on server auth Secret: %w", err)
	}

	logger.Info("Creating server auth Secret for Agent", "secret", secretName)
	if err := r.Create(ctx, secret); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return nil
		}
		return fmt.Errorf("failed to create server auth Secret: %w", err)
	}
	return nil
}

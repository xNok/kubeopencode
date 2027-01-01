// Copyright Contributors to the KubeOpenCode project

// Package opencodeharness runs a real OpenCode server process backed by an
// in-process mock LLM server for deterministic integration testing.
package opencodeharness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kubeopencode/kubeopencode/internal/testutil/mockllm"
)

const (
	defaultPassword       = "test-opencode-password"
	defaultStartupTimeout = 30 * time.Second
	defaultPermissionEnv  = `{"*":"allow"}`
)

// Options configures a Harness instance.
type Options struct {
	// BinaryPath optionally overrides resolution of the opencode binary.
	BinaryPath string
	// Password configures OPENCODE_PASSWORD for HTTP Basic Auth.
	Password string
	// StartupTimeout controls how long Start waits for /api/info readiness.
	StartupTimeout time.Duration
	// ExtraConfig merges additional top-level keys into the generated opencode.json.
	ExtraConfig map[string]any
}

// Harness manages a live OpenCode server paired with an in-process mockllm.Server.
type Harness struct {
	MockLLM      *mockllm.Server
	BinaryPath   string
	ServerURL    string
	Password     string
	WorkspaceDir string
	ConfigPath   string

	env     []string
	cmd     *exec.Cmd
	logs    *syncBuffer
	exited  chan error
	stopped bool
	mu      sync.Mutex
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Start launches an isolated OpenCode server connected to a fresh mockllm.Server.
// All processes and temp directories are cleaned up automatically when t ends.
func Start(t *testing.T, opts Options) *Harness {
	t.Helper()

	bin := resolveBinary(t, opts.BinaryPath)
	password := opts.Password
	if password == "" {
		password = defaultPassword
	}
	startupTimeout := opts.StartupTimeout
	if startupTimeout <= 0 {
		startupTimeout = defaultStartupTimeout
	}

	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	homeDir := filepath.Join(root, "home")
	configDir := filepath.Join(root, "config")
	dataDir := filepath.Join(root, "data")
	cacheDir := filepath.Join(root, "cache")
	stateDir := filepath.Join(root, "state")

	for _, dir := range []string{workspace, homeDir, configDir, dataDir, cacheDir, stateDir} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("opencodeharness: mkdir %s: %v", dir, err)
		}
	}

	initGitRepo(t, workspace)

	mockSrv := mockllm.NewServer()
	t.Cleanup(mockSrv.Close)

	configPath := filepath.Join(configDir, "opencode.json")
	writeConfig(t, configPath, mockSrv.BaseURL(), opts.ExtraConfig)

	port := pickFreePort(t)
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + configDir,
		"XDG_DATA_HOME=" + dataDir,
		"XDG_CACHE_HOME=" + cacheDir,
		"XDG_STATE_HOME=" + stateDir,
		"OPENCODE_CONFIG=" + configPath,
		"OPENCODE_PASSWORD=" + password,
		"OPENCODE_PERMISSION=" + defaultPermissionEnv,
	}

	logs := &syncBuffer{}
	cmd := exec.Command(bin, "serve", "--hostname", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Dir = workspace
	cmd.Env = env
	cmd.Stdout = logs
	cmd.Stderr = logs

	if err := cmd.Start(); err != nil {
		t.Fatalf("opencodeharness: failed to start %s serve: %v", bin, err)
	}

	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
	}()

	h := &Harness{
		MockLLM:      mockSrv,
		BinaryPath:   bin,
		ServerURL:    serverURL,
		Password:     password,
		WorkspaceDir: workspace,
		ConfigPath:   configPath,
		env:          env,
		cmd:          cmd,
		logs:         logs,
		exited:       exited,
	}

	t.Cleanup(func() {
		h.Stop()
		if t.Failed() {
			t.Logf("opencode serve logs:\n%s", h.Logs())
		}
	})

	h.waitReady(t, startupTimeout)
	return h
}

// Logs returns captured stdout and stderr output from the OpenCode server process.
func (h *Harness) Logs() string {
	return h.logs.String()
}

// Stop terminates the OpenCode server process gracefully, falling back to SIGKILL.
func (h *Harness) Stop() {
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		return
	}
	h.stopped = true
	h.mu.Unlock()

	if h.cmd.Process == nil {
		return
	}
	_ = h.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-h.exited:
		_ = err
	case <-time.After(3 * time.Second):
		_ = h.cmd.Process.Kill()
		err := <-h.exited
		_ = err
	}
}

// RunTask executes `opencode run --auto --server <url> --title <title> <prompt>`
// against the harness server and returns combined command output.
func (h *Harness) RunTask(ctx context.Context, title, prompt string) (string, error) {
	cmd := exec.CommandContext(
		ctx,
		h.BinaryPath,
		"run",
		"--auto",
		"--server", h.ServerURL,
		"--title", title,
		prompt,
	)
	cmd.Dir = h.WorkspaceDir
	cmd.Env = h.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (h *Harness) waitReady(t *testing.T, timeout time.Duration) {
	t.Helper()

	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(timeout)
	infoURL := h.ServerURL + "/api/info"

	for {
		select {
		case err := <-h.exited:
			h.mu.Lock()
			h.stopped = true
			h.mu.Unlock()
			t.Fatalf("opencodeharness: opencode serve exited prematurely (%v)\nlogs:\n%s", err, h.Logs())
		default:
		}

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, infoURL, nil)
		if err == nil {
			req.SetBasicAuth("opencode", h.Password)
			resp, doErr := client.Do(req)
			if doErr == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return
				}
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("opencodeharness: timed out waiting for %s\nlogs:\n%s", infoURL, h.Logs())
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func resolveBinary(t *testing.T, explicit string) string {
	t.Helper()

	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	if envBin := os.Getenv("OPENCODE_BIN"); envBin != "" {
		candidates = append(candidates, envBin)
	}
	if repoRoot := findRepoRoot(); repoRoot != "" {
		candidates = append(candidates, filepath.Join(repoRoot, "bin", "opencode"))
	}

	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			abs, err := filepath.Abs(c)
			if err == nil {
				return abs
			}
			return c
		}
	}

	if pathBin, err := exec.LookPath("opencode"); err == nil {
		return pathBin
	}

	t.Fatalf("opencodeharness: opencode binary not found; run `make opencode-integration-test` or set OPENCODE_BIN")
	return ""
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()

	readme := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readme, []byte("# harness workspace\n"), 0o600); err != nil {
		t.Fatalf("opencodeharness: write README.md: %v", err)
	}

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.name", "opencode-harness"},
		{"git", "config", "user.email", "harness@kubeopencode.local"},
		{"git", "add", "README.md"},
		{"git", "commit", "-m", "init"},
	}
	for _, args := range cmds {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("opencodeharness: %v failed: %v\n%s", args, err, string(out))
		}
	}
}

func writeConfig(t *testing.T, path, baseURL string, extra map[string]any) {
	t.Helper()

	cfg := map[string]any{
		"model":  "mock/mock-model",
		"share":  "disabled",
		"update": "disable",
		"providers": map[string]any{
			"mock": map[string]any{
				"name":    "Mock Provider",
				"package": "@opencode/ai/providers/openai-compatible",
				"settings": map[string]any{
					"baseURL": baseURL,
					"apiKey":  "mock-key",
				},
				"models": map[string]any{
					"mock-model": map[string]any{
						"name": "Mock Model",
						"cost": map[string]any{
							"input":  1000,
							"output": 2000,
							"cache": map[string]any{
								"read":  500,
								"write": 500,
							},
						},
						"limit": map[string]any{
							"context": 128000,
							"output":  16384,
						},
						"capabilities": map[string]any{
							"tools": true,
						},
					},
				},
			},
		},
	}

	for k, v := range extra {
		cfg[k] = v
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("opencodeharness: marshal config: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("opencodeharness: write config %s: %v", path, err)
	}
}

func pickFreePort(t *testing.T) int {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("opencodeharness: listen free port: %v", err)
	}
	defer func() { _ = ln.Close() }()

	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("opencodeharness: unexpected addr type: %T", ln.Addr())
	}
	if addr.Port <= 0 {
		t.Fatalf("opencodeharness: invalid port from listener: %v", errors.New("port <= 0"))
	}
	return addr.Port
}

// Copyright Contributors to the KubeOpenCode project

package main

import (
	"reflect"
	"testing"
)

func TestBuildAttachArgsFromHelp(t *testing.T) {
	const localURL = "http://localhost:4096"

	tests := []struct {
		name       string
		helpOutput string
		want       []string
	}{
		{
			name: "OpenCode 2.x with --server flag",
			helpOutput: `Options:
  --standalone        Run with a private server instead of the background service
  --server string     Connect to a server URL instead of the background service
  --continue, -c      Continue the last session`,
			want: []string{"--server", localURL},
		},
		{
			name: "OpenCode 1.x without --server flag",
			helpOutput: `Commands:
  opencode attach <url>   Attach to a running opencode server
  opencode serve          Start a headless opencode server`,
			want: []string{"attach", localURL},
		},
		{
			name:       "empty help output falls back to attach",
			helpOutput: "",
			want:       []string{"attach", localURL},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildAttachArgsFromHelp(tt.helpOutput, localURL)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("buildAttachArgsFromHelp() = %v, want %v", got, tt.want)
			}
		})
	}
}

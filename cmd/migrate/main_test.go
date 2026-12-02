package main

import (
	"strings"
	"testing"
)

func TestRun_ValidationErrors(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	tests := []struct {
		name        string
		args        []string
		wantContain string
	}{
		{
			name:        "missing subcommand",
			args:        []string{},
			wantContain: "usage:",
		},
		{
			name:        "missing dsn",
			args:        []string{"up"},
			wantContain: "DATABASE_URL",
		},
		{
			name:        "unknown subcommand",
			args:        []string{"-dsn", "postgres://orbit:orbit@127.0.0.1:1/orbit?sslmode=disable", "invalid"},
			wantContain: "unknown subcommand",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(tt.args)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tt.name)
			}
			if !strings.Contains(err.Error(), tt.wantContain) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.wantContain)
			}
		})
	}
}

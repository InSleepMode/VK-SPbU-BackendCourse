package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestMain_Helper(t *testing.T) {
	if os.Getenv("RUN_MAIN_SUBPROCESS") != "1" {
		return
	}
	main()
}

func TestMain_StartupErrors(t *testing.T) {
	tests := []struct {
		name        string
		databaseURL string
	}{
		{
			name:        "invalid database url",
			databaseURL: "://invalid-dsn",
		},
		{
			name:        "unreachable postgres",
			databaseURL: "postgres://test:test@127.0.0.1:1/test?sslmode=disable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestMain_Helper$")
			cmd.Env = append(os.Environ(),
				"RUN_MAIN_SUBPROCESS=1",
				"MOVIE_BASE_URL=",
				"HTTP_ADDR=",
				"GRPC_ADDR=",
				"DATABASE_URL="+tc.databaseURL,
			)

			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected non-zero exit code, got nil (output: %s)", string(out))
			}
			if strings.TrimSpace(string(out)) == "" {
				t.Fatal("expected error message in output, got empty")
			}
		})
	}
}

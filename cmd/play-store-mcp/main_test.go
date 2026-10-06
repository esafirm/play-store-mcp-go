package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunMissingCredentialsEnv(t *testing.T) {
	var errBuf bytes.Buffer
	mockGetenv := func(key string) string {
		return ""
	}

	err := run(context.Background(), mockGetenv, &errBuf)
	if err == nil {
		t.Fatal("expected error when PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH is missing, got nil")
	}

	if !strings.Contains(err.Error(), "PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH is required") {
		t.Errorf("unexpected error: %v", err)
	}

	if !strings.Contains(errBuf.String(), "PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required") {
		t.Errorf("missing stderr message, got: %s", errBuf.String())
	}
}

func TestRunMissingCredentialsFile(t *testing.T) {
	var errBuf bytes.Buffer
	mockGetenv := func(key string) string {
		switch key {
		case "PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH":
			return "/non/existent/path/creds.json"
		case "LOG_LEVEL":
			return "debug"
		case "PLAY_STORE_DEFAULT_TRACK":
			return "beta"
		case "PLAY_STORE_APPLICATION_NAME":
			return "Custom App Name"
		default:
			return ""
		}
	}

	err := run(context.Background(), mockGetenv, &errBuf)
	if err == nil {
		t.Fatal("expected error when credentials file does not exist, got nil")
	}

	if !strings.Contains(err.Error(), "service account key file not found") {
		t.Errorf("unexpected error: %v", err)
	}
}

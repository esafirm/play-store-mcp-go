package playstore

import (
	"context"
	"strings"
	"testing"
)

func TestNewGooglePlayClientMissingKeyFile(t *testing.T) {
	config := PlayStoreConfig{
		ServiceAccountKeyPath: "/non/existent/path/to/key.json",
	}

	_, err := NewGooglePlayClient(context.Background(), config, nil)
	if err == nil {
		t.Fatal("expected error for missing credentials file, got nil")
	}

	if !strings.Contains(err.Error(), "service account key file not found") {
		t.Errorf("expected 'service account key file not found', got: %v", err)
	}
}

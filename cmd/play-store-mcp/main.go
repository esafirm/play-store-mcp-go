package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	playmcp "github.com/esafirm/play-store-mcp-go/pkg/mcp"
	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName    = "play-store-mcp"
	serverVersion = "1.0.0"
)

func run(ctx context.Context, getenv func(string) string, errWriter io.Writer) error {
	logLevel := slog.LevelInfo
	if strings.EqualFold(getenv("LOG_LEVEL"), "debug") {
		logLevel = slog.LevelDebug
	}

	logger := slog.New(slog.NewTextHandler(errWriter, &slog.HandlerOptions{
		Level: logLevel,
	}))

	logger.Info("Starting Play Store MCP Server (Go)...", "version", serverVersion)

	keyPath := getenv("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH")
	if keyPath == "" {
		logger.Error("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required")
		fmt.Fprintln(errWriter, "Error: PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required")
		return errors.New("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH is required")
	}

	defaultTrack := getenv("PLAY_STORE_DEFAULT_TRACK")
	if defaultTrack == "" {
		defaultTrack = "internal"
	}

	appName := getenv("PLAY_STORE_APPLICATION_NAME")
	if appName == "" {
		appName = "Play Store MCP Server"
	}

	config := playstore.PlayStoreConfig{
		ServiceAccountKeyPath: keyPath,
		ApplicationName:       appName,
		DefaultTrack:          defaultTrack,
	}

	logger.Info("Configuration loaded",
		"serviceAccountKeyPath", config.ServiceAccountKeyPath,
		"defaultTrack", config.DefaultTrack,
		"applicationName", config.ApplicationName,
	)

	// Initialize Google Play client
	client, err := playstore.NewGooglePlayClient(ctx, config, logger)
	if err != nil {
		logger.Error("Failed to initialize Google Play client", "error", err)
		return fmt.Errorf("failed to initialize client: %w", err)
	}

	// Initialize Play Store service and MCP server
	service := playstore.NewService(client, logger)
	server := playmcp.NewServer(service, playmcp.ServerConfig{
		Name:         serverName,
		Version:      serverVersion,
		DefaultTrack: defaultTrack,
		Console:      client,
	}, logger)

	logger.Info("Connecting server to STDIO transport - ready to process MCP requests")

	transport := &mcp.StdioTransport{}
	if err := server.Run(ctx, transport); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("Server terminated with error", "error", err)
		return err
	}

	logger.Info("Play Store MCP Server stopped gracefully")
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Getenv, os.Stderr); err != nil {
		os.Exit(1)
	}
}

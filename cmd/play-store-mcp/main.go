package main

import (
	"context"
	"errors"
	"fmt"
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

func main() {
	// Configure logging strictly to stderr to keep stdout pure for MCP JSON-RPC
	logLevel := slog.LevelInfo
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		logLevel = slog.LevelDebug
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: logLevel,
	}))
	slog.SetDefault(logger)

	logger.Info("Starting Play Store MCP Server (Go)...", "version", serverVersion)

	keyPath := os.Getenv("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH")
	if keyPath == "" {
		logger.Error("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required")
		fmt.Fprintln(os.Stderr, "Error: PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required")
		os.Exit(1)
	}

	defaultTrack := os.Getenv("PLAY_STORE_DEFAULT_TRACK")
	if defaultTrack == "" {
		defaultTrack = "internal"
	}

	appName := os.Getenv("PLAY_STORE_APPLICATION_NAME")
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Initialize Google Play client
	client, err := playstore.NewGooglePlayClient(ctx, config, logger)
	if err != nil {
		logger.Error("Failed to initialize Google Play client", "error", err)
		os.Exit(1)
	}

	// Initialize Play Store service and MCP server
	service := playstore.NewService(client, logger)
	server := playmcp.NewServer(service, playmcp.ServerConfig{
		Name:         serverName,
		Version:      serverVersion,
		DefaultTrack: defaultTrack,
	}, logger)

	logger.Info("Connecting server to STDIO transport - ready to process MCP requests")

	transport := &mcp.StdioTransport{}
	if err := server.Run(ctx, transport); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("Server terminated with error", "error", err)
		os.Exit(1)
	}

	logger.Info("Play Store MCP Server stopped gracefully")
}

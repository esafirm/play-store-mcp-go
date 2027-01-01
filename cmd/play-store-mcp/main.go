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

// connect reads the settings and signs in to Google Play.
func connect(ctx context.Context, getenv func(string) string, errWriter io.Writer, logger *slog.Logger) (*playstore.Service, *playstore.GooglePlayClient, string, error) {
	keyPath := getenv("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH")
	if keyPath == "" {
		logger.Error("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required")
		fmt.Fprintln(errWriter, "Error: PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH environment variable is required")
		return nil, nil, "", errors.New("PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH is required")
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
		return nil, nil, "", fmt.Errorf("failed to initialize client: %w", err)
	}

	return playstore.NewService(client, logger), client, defaultTrack, nil
}

func newLogger(getenv func(string) string, errWriter io.Writer, level slog.Level) *slog.Logger {
	if strings.EqualFold(getenv("LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(errWriter, &slog.HandlerOptions{Level: level}))
}

// run serves MCP over stdin and stdout.
func run(ctx context.Context, getenv func(string) string, errWriter io.Writer) error {
	logger := newLogger(getenv, errWriter, slog.LevelInfo)
	logger.Info("Starting Play Store MCP Server (Go)...", "version", serverVersion)

	service, client, defaultTrack, err := connect(ctx, getenv, errWriter, logger)
	if err != nil {
		return err
	}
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

	if len(os.Args) > 1 && os.Args[1] == "cli" {
		err := runCLI(ctx, os.Args[2:], os.Getenv, os.Stdout, func() (*playstore.Service, playstore.ConsoleClient, error) {
			service, client, _, err := connect(ctx, os.Getenv, io.Discard, newLogger(os.Getenv, os.Stderr, slog.LevelError+1))
			return service, client, err
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "play-store:", err)
			if errors.As(err, new(usageError)) {
				os.Exit(2)
			}
			os.Exit(1)
		}
		return
	}

	if err := run(ctx, os.Getenv, os.Stderr); err != nil {
		os.Exit(1)
	}
}

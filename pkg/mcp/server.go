package mcp

import (
	"log/slog"

	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ServerConfig configures the MCP server metadata and defaults.
type ServerConfig struct {
	Name         string
	Version      string
	DefaultTrack string
}

// NewServer initializes a new MCP Server and registers all Play Store tools.
func NewServer(service *playstore.Service, cfg ServerConfig, logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.Name == "" {
		cfg.Name = "play-store-mcp"
	}
	if cfg.Version == "" {
		cfg.Version = "1.0.0"
	}
	if cfg.DefaultTrack == "" {
		cfg.DefaultTrack = "internal"
	}

	server := mcp.NewServer(
		&mcp.Implementation{
			Name:    cfg.Name,
			Version: cfg.Version,
		},
		nil,
	)

	RegisterTools(server, service, cfg.DefaultTrack, logger)

	return server
}

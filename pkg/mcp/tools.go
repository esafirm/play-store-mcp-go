package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DeployAppInput defines the parameters for the deploy_app tool.
type DeployAppInput struct {
	PackageName       string  `json:"packageName" jsonschema:"Package name of the app (e.g. com.example.myapp)"`
	Track             string  `json:"track,omitempty" jsonschema:"Release track: internal, alpha, beta, production"`
	APKPath           string  `json:"apkPath" jsonschema:"Path to APK or AAB file"`
	VersionCode       int64   `json:"versionCode" jsonschema:"Version code (must be higher than current)"`
	ReleaseNotes      string  `json:"releaseNotes,omitempty" jsonschema:"Release notes for this version"`
	RolloutPercentage float64 `json:"rolloutPercentage,omitempty" jsonschema:"Rollout percentage (0.0 to 1.0, default: 1.0 for full rollout)"`
}

// PromoteReleaseInput defines the parameters for the promote_release tool.
type PromoteReleaseInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	FromTrack   string `json:"fromTrack,omitempty" jsonschema:"Source track (internal, alpha, beta)"`
	ToTrack     string `json:"toTrack,omitempty" jsonschema:"Target track (alpha, beta, production)"`
	VersionCode int64  `json:"versionCode" jsonschema:"Version code to promote"`
}

// GetReleasesInput defines the parameters for the get_releases tool.
type GetReleasesInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app (e.g. com.example.myapp)"`
}

// RegisterTools registers all Play Store tools to the given MCP server.
func RegisterTools(server *mcp.Server, service *playstore.Service, defaultTrack string, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	if defaultTrack == "" {
		defaultTrack = "internal"
	}

	logger.Info("Registering Play Store tools...")

	// 1. deploy_app
	mcp.AddTool(server, &mcp.Tool{
		Name:        "deploy_app",
		Description: "Deploy a new version of an app to Play Store",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input DeployAppInput) (*mcp.CallToolResult, any, error) {
		track := strings.TrimSpace(input.Track)
		if track == "" {
			track = defaultTrack
		}

		rollout := input.RolloutPercentage
		if rollout <= 0.0 || rollout > 1.0 {
			rollout = 1.0
		}

		logger.Info("Tool deploy_app called",
			"packageName", input.PackageName,
			"track", track,
			"versionCode", input.VersionCode,
			"rolloutPercentage", rollout,
		)

		result, err := service.DeployApp(ctx, playstore.DeployRequest{
			PackageName:       input.PackageName,
			Track:             track,
			APKPath:           input.APKPath,
			VersionCode:       input.VersionCode,
			ReleaseNotes:      input.ReleaseNotes,
			RolloutPercentage: rollout,
		})

		if err != nil {
			result = &playstore.PlayStoreDeploymentResult{
				Success:     false,
				PackageName: input.PackageName,
				Track:       track,
				VersionCode: input.VersionCode,
				Message:     err.Error(),
				Error:       err,
			}
		}

		formatted := service.FormatDeployResult(result)
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: formatted},
			},
			IsError: !result.Success,
		}, nil, nil
	})

	// 2. promote_release
	mcp.AddTool(server, &mcp.Tool{
		Name:        "promote_release",
		Description: "Promote a release from one track to another (e.g., alpha to beta)",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input PromoteReleaseInput) (*mcp.CallToolResult, any, error) {
		fromTrack := strings.TrimSpace(input.FromTrack)
		if fromTrack == "" {
			fromTrack = "internal"
		}
		toTrack := strings.TrimSpace(input.ToTrack)
		if toTrack == "" {
			toTrack = "alpha"
		}

		logger.Info("Tool promote_release called",
			"packageName", input.PackageName,
			"fromTrack", fromTrack,
			"toTrack", toTrack,
			"versionCode", input.VersionCode,
		)

		result, err := service.PromoteRelease(ctx, playstore.PromoteRequest{
			PackageName: input.PackageName,
			FromTrack:   fromTrack,
			ToTrack:     toTrack,
			VersionCode: input.VersionCode,
		})

		if err != nil {
			result = &playstore.PlayStoreDeploymentResult{
				Success:     false,
				PackageName: input.PackageName,
				Track:       toTrack,
				VersionCode: input.VersionCode,
				Message:     err.Error(),
				Error:       err,
			}
		}

		formatted := service.FormatPromoteResult(result, fromTrack)
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: formatted},
			},
			IsError: !result.Success,
		}, nil, nil
	})

	// 3. get_releases
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_releases",
		Description: "Get current status of app releases and deployments for a specific package",
	}, func(ctx context.Context, req *mcp.CallToolRequest, input GetReleasesInput) (*mcp.CallToolResult, any, error) {
		pkg := strings.TrimSpace(input.PackageName)
		if pkg == "" {
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: "Error: packageName is required"},
				},
				IsError: true,
			}, nil, fmt.Errorf("packageName is required")
		}

		logger.Info("Tool get_releases called", "packageName", pkg)

		releasesJSON, err := service.GetReleases(ctx, pkg)
		if err != nil {
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: fmt.Sprintf("Error fetching releases: %s", err)},
				},
				IsError: true,
			}, nil, err
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: releasesJSON},
			},
		}, nil, nil
	})

	logger.Info("Play Store tools registered successfully: deploy_app, promote_release, get_releases")
}

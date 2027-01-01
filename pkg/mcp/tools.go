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
	PackageName       string   `json:"packageName" jsonschema:"Package name of the app (e.g. com.example.myapp)"`
	Track             string   `json:"track,omitempty" jsonschema:"Release track: internal, alpha, beta, production"`
	APKPath           string   `json:"apkPath" jsonschema:"Path to APK or AAB file"`
	VersionCode       int64    `json:"versionCode" jsonschema:"Version code (must be higher than current)"`
	ReleaseNotes      string   `json:"releaseNotes,omitempty" jsonschema:"Release notes for this version"`
	SymbolFiles       []string `json:"symbolFiles,omitempty" jsonschema:"Absolute paths to an R8 mapping.txt and/or a native debug symbols .zip for this version. Not needed when the AAB already bundles them"`
	ValidateOnly      bool     `json:"validateOnly,omitempty" jsonschema:"Upload and let Play check the release, then discard it. Nothing is published"`
	RolloutPercentage *float64 `json:"rolloutPercentage,omitempty" jsonschema:"Fraction of users, above 0 and up to 1: 0.1 is 10%, 1 is everyone. Required for production, otherwise 1"`
}

// PromoteReleaseInput defines the parameters for the promote_release tool.
type PromoteReleaseInput struct {
	PackageName       string   `json:"packageName" jsonschema:"Package name of the app"`
	FromTrack         string   `json:"fromTrack,omitempty" jsonschema:"Source track (internal, alpha, beta)"`
	ToTrack           string   `json:"toTrack,omitempty" jsonschema:"Target track (alpha, beta, production)"`
	VersionCode       int64    `json:"versionCode" jsonschema:"Version code to promote"`
	RolloutPercentage *float64 `json:"rolloutPercentage,omitempty" jsonschema:"Fraction of users, above 0 and up to 1: 0.1 is 10%, 1 is everyone. Required for production, otherwise 1"`
	ValidateOnly      bool     `json:"validateOnly,omitempty" jsonschema:"Let Play check the promotion, then discard it. Nothing is published"`
}

// GetReleasesInput defines the parameters for the get_releases tool.
type GetReleasesInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app (e.g. com.example.myapp)"`
}

// GetANRsInput defines the parameters for the get_anrs tool.
type GetANRsInput struct {
	PackageName          string `json:"packageName" jsonschema:"Package name of the app (e.g. com.example.myapp)"`
	PageSize             int64  `json:"pageSize,omitempty" jsonschema:"Number of ANRs to fetch (default: 5, max: 50)"`
	UserPerceivedOnly    *bool  `json:"userPerceivedOnly,omitempty" jsonschema:"Whether to return only user-perceived ANRs (default: true)"`
	ExcludeNonActionable *bool  `json:"excludeNonActionable,omitempty" jsonschema:"Whether to exclude non-actionable ANRs such as 'Main thread idle' (default: false)"`
	OrderBy              string `json:"orderBy,omitempty" jsonschema:"Ordering criteria: 'errorReportCount desc' or 'distinctUsers desc' (default: 'errorReportCount desc')"`
	IncludeSampleReport  bool   `json:"includeSampleReport,omitempty" jsonschema:"Whether to include a sample report and stack trace snippet for each ANR (default: false)"`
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
		Annotations: writes(),
	}, func(ctx context.Context, req *mcp.CallToolRequest, input DeployAppInput) (*mcp.CallToolResult, any, error) {
		track := strings.TrimSpace(input.Track)
		if track == "" {
			track = defaultTrack
		}

		result, err := service.DeployApp(ctx, playstore.DeployRequest{
			PackageName:  input.PackageName,
			Track:        track,
			APKPath:      input.APKPath,
			VersionCode:  input.VersionCode,
			ReleaseNotes: input.ReleaseNotes,
			Rollout:      input.RolloutPercentage,
			SymbolFiles:  input.SymbolFiles,
			ValidateOnly: input.ValidateOnly,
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
		Annotations: writes(),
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
			"validateOnly", input.ValidateOnly,
		)

		result, err := service.PromoteRelease(ctx, playstore.PromoteRequest{
			PackageName:  input.PackageName,
			FromTrack:    fromTrack,
			ToTrack:      toTrack,
			VersionCode:  input.VersionCode,
			Rollout:      input.RolloutPercentage,
			ValidateOnly: input.ValidateOnly,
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
		Description: "List an app's releases on the production, beta, alpha and internal tracks: version codes and review status, without rollout percentages",
		Annotations: readOnly(),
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
			}, nil, nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: releasesJSON},
			},
		}, nil, nil
	})

	// 4. get_anrs
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_anrs",
		Description: "Get top Application Not Responding (ANR) error issues for a specific package from Android Vitals / Google Play Console",
		Annotations: readOnly(),
	}, func(ctx context.Context, req *mcp.CallToolRequest, input GetANRsInput) (*mcp.CallToolResult, any, error) {
		pkg := strings.TrimSpace(input.PackageName)
		if pkg == "" {
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: "Error: packageName is required"},
				},
				IsError: true,
			}, nil, nil
		}

		userPerceived := true
		if input.UserPerceivedOnly != nil {
			userPerceived = *input.UserPerceivedOnly
		}

		excludeNonActionable := false
		if input.ExcludeNonActionable != nil {
			excludeNonActionable = *input.ExcludeNonActionable
		}

		pageSize := input.PageSize
		if pageSize <= 0 {
			pageSize = 5
		}

		orderBy := strings.TrimSpace(input.OrderBy)
		if orderBy == "" {
			orderBy = "errorReportCount desc"
		}

		logger.Info("Tool get_anrs called",
			"packageName", pkg,
			"pageSize", pageSize,
			"userPerceivedOnly", userPerceived,
			"excludeNonActionable", excludeNonActionable,
			"orderBy", orderBy,
		)

		anrsJSON, err := service.GetANRs(ctx, playstore.GetANRsRequest{
			PackageName:          pkg,
			PageSize:             pageSize,
			UserPerceivedOnly:    userPerceived,
			ExcludeNonActionable: excludeNonActionable,
			OrderBy:              orderBy,
			IncludeSampleReport:  input.IncludeSampleReport,
		})
		if err != nil {
			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: fmt.Sprintf("Error fetching ANRs: %s", err)},
				},
				IsError: true,
			}, nil, nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: anrsJSON},
			},
		}, nil, nil
	})

	logger.Info("Play Store tools registered successfully: deploy_app, promote_release, get_releases, get_anrs")
}

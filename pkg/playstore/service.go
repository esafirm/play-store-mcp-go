package playstore

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// Service provides high-level business logic for Play Store operations.
type Service struct {
	client Client
	logger *slog.Logger
}

// NewService creates a new Play Store service.
func NewService(client Client, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		client: client,
		logger: logger,
	}
}

// DefaultTracks are the tracks every app has.
var DefaultTracks = []string{"production", "beta", "alpha", "internal"}

// GetReleases returns the releases on the given tracks, or on DefaultTracks, as JSON. It only reads.
func (s *Service) GetReleases(ctx context.Context, packageName string, tracks ...string) (string, error) {
	if strings.TrimSpace(packageName) == "" {
		return "", fmt.Errorf("packageName is required")
	}
	if len(tracks) == 0 {
		tracks = DefaultTracks
	}

	releases, err := s.client.GetReleases(ctx, packageName, tracks)
	if err != nil {
		return "", fmt.Errorf("failed to get releases: %w", err)
	}

	response := ReleasesResponse{
		PackageName: packageName,
		Releases:    releases,
		Summary: ReleasesSummary{
			TotalReleases: len(releases),
		},
		LastUpdate: time.Now().UTC().Format(time.RFC3339),
	}

	bytes, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to format releases JSON: %w", err)
	}

	return string(bytes), nil
}

// GetANRs fetches ANR error issues and returns a formatted JSON string summary.
func (s *Service) GetANRs(ctx context.Context, req GetANRsRequest) (string, error) {
	pkg := strings.TrimSpace(req.PackageName)
	if pkg == "" {
		return "", fmt.Errorf("packageName is required")
	}
	req.PackageName = pkg

	if req.PageSize <= 0 {
		req.PageSize = 5
	} else if req.PageSize > 50 {
		req.PageSize = 50
	}

	if strings.TrimSpace(req.OrderBy) == "" {
		req.OrderBy = "errorReportCount desc"
	}

	s.logger.Debug("Fetching ANRs for package",
		"packageName", req.PackageName,
		"pageSize", req.PageSize,
		"userPerceivedOnly", req.UserPerceivedOnly,
		"excludeNonActionable", req.ExcludeNonActionable,
		"orderBy", req.OrderBy,
	)

	issues, err := s.client.GetANRs(ctx, req)
	if err != nil {
		return "", fmt.Errorf("failed to get ANRs: %w", err)
	}

	filter := "errorIssueType = ANR"
	if req.UserPerceivedOnly {
		filter = "errorIssueType = ANR AND isUserPerceived"
	}
	if req.ExcludeNonActionable {
		filter += " [excluding non-actionable/idle]"
	}

	response := ANRsResponse{
		PackageName: req.PackageName,
		TotalIssues: len(issues),
		Filter:      filter,
		OrderBy:     req.OrderBy,
		Issues:      issues,
		LastUpdate:  time.Now().UTC().Format(time.RFC3339),
	}

	bytes, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to format ANRs JSON: %w", err)
	}

	return string(bytes), nil
}

// DeployApp executes application deployment via the underlying client.
func (s *Service) DeployApp(ctx context.Context, req DeployRequest) (*PlayStoreDeploymentResult, error) {
	rollout, err := CheckRollout(req.Track, req.Rollout)
	if err != nil {
		return nil, err
	}
	req.Rollout = &rollout

	s.logger.Info("Deploying app",
		"packageName", req.PackageName,
		"track", req.Track,
		"versionCode", req.VersionCode,
		"rollout", rollout,
	)
	return s.client.DeployApp(ctx, req)
}

// PromoteRelease executes release promotion via the underlying client.
func (s *Service) PromoteRelease(ctx context.Context, req PromoteRequest) (*PlayStoreDeploymentResult, error) {
	rollout, err := CheckRollout(req.ToTrack, req.Rollout)
	if err != nil {
		return nil, err
	}
	req.Rollout = &rollout

	s.logger.Info("Promoting release",
		"packageName", req.PackageName,
		"fromTrack", req.FromTrack,
		"toTrack", req.ToTrack,
		"versionCode", req.VersionCode,
		"rollout", rollout,
	)
	return s.client.PromoteRelease(ctx, req)
}

// FormatDeployResult formats deployment results into human-readable markdown.
func (s *Service) FormatDeployResult(res *PlayStoreDeploymentResult) string {
	var b strings.Builder
	if res.ValidateOnly {
		return fmt.Sprintf("🧪 Validation Passed\n================================\nPackage Name: %s\nTrack: %s\nVersion Code: %d\n\n%s\n", res.PackageName, res.Track, res.VersionCode, res.Message)
	}
	if res.Success {
		b.WriteString("🚀 App Deployment Successful\n")
		b.WriteString("================================\n")
		b.WriteString(fmt.Sprintf("Package Name: %s\n", res.PackageName))
		b.WriteString(fmt.Sprintf("Track: %s\n", res.Track))
		b.WriteString(fmt.Sprintf("Version Code: %d\n", res.VersionCode))
		b.WriteString(fmt.Sprintf("Deployment ID: %s\n\n", res.DeploymentID))
		b.WriteString(fmt.Sprintf("✅ %s\n", res.Message))
		b.WriteString(fmt.Sprintf("Started at: %s\n", time.Now().UTC().Format(time.RFC3339)))
	} else {
		b.WriteString("❌ App Deployment Failed\n")
		b.WriteString("================================\n")
		b.WriteString(fmt.Sprintf("Package Name: %s\n", res.PackageName))
		b.WriteString(fmt.Sprintf("Track: %s\n", res.Track))
		b.WriteString(fmt.Sprintf("Version Code: %d\n\n", res.VersionCode))
		b.WriteString(fmt.Sprintf("Error: %s\n", res.Message))
		if res.Error != nil {
			b.WriteString(fmt.Sprintf("Details: %s\n", res.Error.Error()))
		}
	}
	return b.String()
}

// FormatPromoteResult formats release promotion results into human-readable markdown.
func (s *Service) FormatPromoteResult(res *PlayStoreDeploymentResult, fromTrack string) string {
	var b strings.Builder
	if res.ValidateOnly {
		return fmt.Sprintf("🧪 Validation Passed\n================================\nPackage Name: %s\nTrack: %s\nVersion Code: %d\n\n%s\n", res.PackageName, res.Track, res.VersionCode, res.Message)
	}
	if res.Success {
		b.WriteString("⬆️ Release Promotion Successful\n")
		b.WriteString("============================\n")
		b.WriteString(fmt.Sprintf("Package Name: %s\n", res.PackageName))
		b.WriteString(fmt.Sprintf("Version Code: %d\n", res.VersionCode))
		b.WriteString(fmt.Sprintf("From Track: %s\n", fromTrack))
		b.WriteString(fmt.Sprintf("To Track: %s\n", res.Track))
		b.WriteString(fmt.Sprintf("Promotion ID: %s\n\n", res.DeploymentID))
		b.WriteString(fmt.Sprintf("✅ %s\n", res.Message))
		b.WriteString(fmt.Sprintf("Completed at: %s\n", time.Now().UTC().Format(time.RFC3339)))
	} else {
		b.WriteString("❌ Release Promotion Failed\n")
		b.WriteString("============================\n")
		b.WriteString(fmt.Sprintf("Package Name: %s\n", res.PackageName))
		b.WriteString(fmt.Sprintf("Version Code: %d\n", res.VersionCode))
		b.WriteString(fmt.Sprintf("From Track: %s\n", fromTrack))
		b.WriteString(fmt.Sprintf("To Track: %s\n\n", res.Track))
		b.WriteString(fmt.Sprintf("Error: %s\n", res.Message))
		if res.Error != nil {
			b.WriteString(fmt.Sprintf("Details: %s\n", res.Error.Error()))
		}
	}
	return b.String()
}

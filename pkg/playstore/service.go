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

// GetReleases fetches releases and returns a pretty-printed JSON string summary.
func (s *Service) GetReleases(ctx context.Context, packageName string) (string, error) {
	if strings.TrimSpace(packageName) == "" {
		return "", fmt.Errorf("packageName is required")
	}

	s.logger.Debug("Fetching releases for package", "packageName", packageName)

	releases, err := s.client.GetReleases(ctx, packageName)
	if err != nil {
		return "", fmt.Errorf("failed to get releases: %w", err)
	}

	activeCount := 0
	completedCount := 0
	for _, r := range releases {
		switch r.Status {
		case "inProgress":
			activeCount++
		case "completed":
			completedCount++
		}
	}

	response := ReleasesResponse{
		PackageName: packageName,
		Releases:    releases,
		Summary: ReleasesSummary{
			TotalReleases:     len(releases),
			ActiveReleases:    activeCount,
			CompletedReleases: completedCount,
		},
		LastUpdate: time.Now().UTC().Format(time.RFC3339),
	}

	bytes, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to format releases JSON: %w", err)
	}

	return string(bytes), nil
}

// DeployApp executes application deployment via the underlying client.
func (s *Service) DeployApp(ctx context.Context, req DeployRequest) (*PlayStoreDeploymentResult, error) {
	s.logger.Info("Deploying app",
		"packageName", req.PackageName,
		"track", req.Track,
		"versionCode", req.VersionCode,
		"rolloutPercentage", req.RolloutPercentage,
	)
	return s.client.DeployApp(ctx, req)
}

// PromoteRelease executes release promotion via the underlying client.
func (s *Service) PromoteRelease(ctx context.Context, req PromoteRequest) (*PlayStoreDeploymentResult, error) {
	s.logger.Info("Promoting release",
		"packageName", req.PackageName,
		"fromTrack", req.FromTrack,
		"toTrack", req.ToTrack,
		"versionCode", req.VersionCode,
	)
	return s.client.PromoteRelease(ctx, req)
}

// FormatDeployResult formats deployment results into human-readable markdown.
func (s *Service) FormatDeployResult(res *PlayStoreDeploymentResult) string {
	var b strings.Builder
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

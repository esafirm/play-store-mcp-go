package playstore

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"google.golang.org/api/androidpublisher/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/api/playdeveloperreporting/v1beta1"
	htransport "google.golang.org/api/transport/http"
)

// Client defines the interface for interacting with the Google Play Console API.
type Client interface {
	GetReleases(ctx context.Context, packageName string) ([]PlayStoreRelease, error)
	DeployApp(ctx context.Context, req DeployRequest) (*PlayStoreDeploymentResult, error)
	PromoteRelease(ctx context.Context, req PromoteRequest) (*PlayStoreDeploymentResult, error)
	GetANRs(ctx context.Context, req GetANRsRequest) ([]PlayStoreANRIssue, error)
}

// GooglePlayClient implements the Client interface using Google Play APIs.
type GooglePlayClient struct {
	service          *androidpublisher.Service
	reportingService *playdeveloperreporting.Service
	httpClient       *http.Client // authorized client for raw Reporting API calls
	editMu           sync.Mutex   // Play keeps one open edit per app and account, so edits run one at a time
	config           PlayStoreConfig
	logger           *slog.Logger
}

// NewGooglePlayClient creates and initializes a GooglePlayClient.
func NewGooglePlayClient(ctx context.Context, config PlayStoreConfig, logger *slog.Logger) (*GooglePlayClient, error) {
	if logger == nil {
		logger = slog.Default()
	}

	logger.Info("Initializing Google Play Console API client...", "keyPath", config.ServiceAccountKeyPath)

	if _, err := os.Stat(config.ServiceAccountKeyPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("service account key file not found: %s", config.ServiceAccountKeyPath)
	}

	opts := []option.ClientOption{
		option.WithCredentialsFile(config.ServiceAccountKeyPath),
		option.WithScopes(
			androidpublisher.AndroidpublisherScope,
			playdeveloperreporting.PlaydeveloperreportingScope,
		),
	}

	if config.ApplicationName != "" {
		opts = append(opts, option.WithUserAgent(config.ApplicationName))
	}

	service, err := androidpublisher.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Google Play API client: %w", err)
	}

	reportingService, err := playdeveloperreporting.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Google Play Reporting API client: %w", err)
	}

	httpClient, _, err := htransport.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Reporting API HTTP client: %w", err)
	}

	logger.Info("Google Play Console API client initialized successfully")
	return &GooglePlayClient{
		service:          service,
		reportingService: reportingService,
		httpClient:       httpClient,
		config:           config,
		logger:           logger,
	}, nil
}

// GetReleases retrieves all track releases for a specific package name.
func (c *GooglePlayClient) GetReleases(ctx context.Context, packageName string) ([]PlayStoreRelease, error) {
	c.editMu.Lock()
	defer c.editMu.Unlock()
	c.logger.Debug("Fetching releases for package", "packageName", packageName)

	edit, err := c.service.Edits.Insert(packageName, nil).Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("failed to insert edit for %s: %w", packageName, err)
	}
	editID := edit.Id

	// Ensure the read edit is always cleaned up
	defer func() {
		if delErr := c.service.Edits.Delete(packageName, editID).Context(ctx).Do(); delErr != nil {
			c.logger.Warn("Failed to delete read edit", "editId", editID, "error", delErr)
		}
	}()

	tracksResponse, err := c.service.Edits.Tracks.List(packageName, editID).Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("failed to list tracks for %s: %w", packageName, err)
	}

	now := time.Now().UnixMilli()
	var releases []PlayStoreRelease

	for _, track := range tracksResponse.Tracks {
		trackName := track.Track
		if trackName == "" {
			trackName = "unknown"
		}

		for _, release := range track.Releases {
			var versionCode int64
			if len(release.VersionCodes) > 0 {
				versionCode = release.VersionCodes[0]
			}

			rolloutPercentage := int(release.UserFraction * 100)
			if rolloutPercentage == 0 && release.Status == "completed" {
				rolloutPercentage = 100
			}

			var completedTime *int64
			if release.Status == "completed" {
				completedTime = &now
			}

			status := release.Status
			if status == "" {
				status = "unknown"
			}

			releases = append(releases, PlayStoreRelease{
				PackageName:       packageName,
				Track:             trackName,
				Status:            status,
				VersionCode:       versionCode,
				RolloutPercentage: rolloutPercentage,
				StartTime:         now,
				CompletedTime:     completedTime,
			})
		}
	}

	return releases, nil
}

// DeployApp uploads a binary (APK or AAB), updates the track, and commits the edit.
func (c *GooglePlayClient) DeployApp(ctx context.Context, req DeployRequest) (*PlayStoreDeploymentResult, error) {
	c.editMu.Lock()
	defer c.editMu.Unlock()
	c.logger.Info("Deploying app",
		"packageName", req.PackageName,
		"track", req.Track,
		"versionCode", req.VersionCode,
		"rolloutPercentage", req.RolloutPercentage,
	)

	// Verify binary file exists
	if _, err := os.Stat(req.APKPath); os.IsNotExist(err) {
		return &PlayStoreDeploymentResult{
			Success:     false,
			PackageName: req.PackageName,
			Track:       req.Track,
			VersionCode: req.VersionCode,
			Message:     fmt.Sprintf("APK/AAB file not found: %s", req.APKPath),
			Error:       err,
		}, nil
	}

	file, err := os.Open(req.APKPath)
	if err != nil {
		return &PlayStoreDeploymentResult{
			Success:     false,
			PackageName: req.PackageName,
			Track:       req.Track,
			VersionCode: req.VersionCode,
			Message:     fmt.Sprintf("Failed to open file %s: %s", req.APKPath, err),
			Error:       err,
		}, nil
	}
	defer file.Close()

	for _, path := range req.SymbolFiles {
		if _, err := os.Stat(path); err != nil {
			return &PlayStoreDeploymentResult{
				Success:     false,
				PackageName: req.PackageName,
				Track:       req.Track,
				VersionCode: req.VersionCode,
				Message:     fmt.Sprintf("Cannot read symbol file: %s", err),
				Error:       err,
			}, nil
		}
	}

	// 1. Create a new edit
	edit, err := c.service.Edits.Insert(req.PackageName, nil).Context(ctx).Do()
	if err != nil {
		return &PlayStoreDeploymentResult{
			Success:     false,
			PackageName: req.PackageName,
			Track:       req.Track,
			VersionCode: req.VersionCode,
			Message:     fmt.Sprintf("Failed to create edit: %s", err),
			Error:       err,
		}, nil
	}
	editID := edit.Id
	c.logger.Debug("Created edit", "editId", editID)

	// Drop the edit unless it gets committed
	committed := false
	defer func() {
		if !committed {
			c.discardEdit(ctx, req.PackageName, editID)
		}
	}()

	// 2. Upload binary (.aab or .apk) with extended timeout (up to 10 minutes)
	uploadCtx, cancelUpload := context.WithTimeout(ctx, 10*time.Minute)
	defer cancelUpload()

	isAAB := strings.HasSuffix(strings.ToLower(req.APKPath), ".aab")
	if isAAB {
		_, err = c.service.Edits.Bundles.Upload(req.PackageName, editID).
			Context(uploadCtx).
			Media(file, googleapi.ContentType("application/octet-stream")).
			Do()
	} else {
		_, err = c.service.Edits.Apks.Upload(req.PackageName, editID).
			Context(uploadCtx).
			Media(file, googleapi.ContentType("application/vnd.android.package-archive")).
			Do()
	}

	if err != nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.Track,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Upload failed: %s", err),
			Error:        err,
		}, nil
	}
	c.logger.Debug("Upload completed", "versionCode", req.VersionCode)

	for _, path := range req.SymbolFiles {
		if _, err := c.uploadSymbols(ctx, req.PackageName, editID, req.VersionCode, path); err != nil {
			return &PlayStoreDeploymentResult{
				Success:      false,
				DeploymentID: editID,
				PackageName:  req.PackageName,
				Track:        req.Track,
				VersionCode:  req.VersionCode,
				Message:      err.Error(),
				Error:        err,
			}, nil
		}
	}

	// 3. Prepare TrackRelease
	release := &androidpublisher.TrackRelease{
		Name:         fmt.Sprintf("Release %d", req.VersionCode),
		VersionCodes: []int64{req.VersionCode},
	}

	if req.RolloutPercentage > 0 && req.RolloutPercentage < 1.0 {
		release.Status = "inProgress"
		release.UserFraction = req.RolloutPercentage
	} else {
		release.Status = "completed"
	}

	if strings.TrimSpace(req.ReleaseNotes) != "" {
		release.ReleaseNotes = []*androidpublisher.LocalizedText{
			{
				Language: "en-US",
				Text:     req.ReleaseNotes,
			},
		}
	}

	// 4. Update the track
	trackUpdate := &androidpublisher.Track{
		Track:    req.Track,
		Releases: []*androidpublisher.TrackRelease{release},
	}

	if _, err := c.service.Edits.Tracks.Update(req.PackageName, editID, req.Track, trackUpdate).Context(ctx).Do(); err != nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.Track,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Track update failed: %s", err),
			Error:        err,
		}, nil
	}

	// 5. Commit the edit, or only check it
	if err := c.finishEdit(ctx, req.PackageName, editID, req.ValidateOnly); err != nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.Track,
			VersionCode:  req.VersionCode,
			Message:      err.Error(),
			Error:        err,
		}, nil
	}
	if req.ValidateOnly {
		return &PlayStoreDeploymentResult{
			Success:      true,
			ValidateOnly: true,
			PackageName:  req.PackageName,
			Track:        req.Track,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Play accepts version %d on the %s track. Nothing was published", req.VersionCode, req.Track),
		}, nil
	}
	committed = true

	c.logger.Info("Successfully deployed app",
		"packageName", req.PackageName,
		"versionCode", req.VersionCode,
		"track", req.Track,
	)

	return &PlayStoreDeploymentResult{
		Success:      true,
		DeploymentID: editID,
		PackageName:  req.PackageName,
		Track:        req.Track,
		VersionCode:  req.VersionCode,
		Message:      fmt.Sprintf("Successfully deployed to %s track", req.Track),
	}, nil
}

// PromoteRelease promotes an existing version code from one track to another.
func (c *GooglePlayClient) PromoteRelease(ctx context.Context, req PromoteRequest) (*PlayStoreDeploymentResult, error) {
	c.editMu.Lock()
	defer c.editMu.Unlock()
	c.logger.Info("Promoting release",
		"packageName", req.PackageName,
		"versionCode", req.VersionCode,
		"fromTrack", req.FromTrack,
		"toTrack", req.ToTrack,
	)

	// 1. Create a new edit
	edit, err := c.service.Edits.Insert(req.PackageName, nil).Context(ctx).Do()
	if err != nil {
		return &PlayStoreDeploymentResult{
			Success:     false,
			PackageName: req.PackageName,
			Track:       req.ToTrack,
			VersionCode: req.VersionCode,
			Message:     fmt.Sprintf("Promotion failed: %s", err),
			Error:       err,
		}, nil
	}
	editID := edit.Id

	// Drop the edit unless it gets committed
	committed := false
	defer func() {
		if !committed {
			c.discardEdit(ctx, req.PackageName, editID)
		}
	}()

	// 2. Fetch releases from source track
	sourceTrackData, err := c.service.Edits.Tracks.Get(req.PackageName, editID, req.FromTrack).Context(ctx).Do()
	if err != nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.ToTrack,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Failed to get source track %s: %s", req.FromTrack, err),
			Error:        err,
		}, nil
	}

	var sourceRelease *androidpublisher.TrackRelease
	for _, release := range sourceTrackData.Releases {
		for _, vc := range release.VersionCodes {
			if vc == req.VersionCode {
				sourceRelease = release
				break
			}
		}
		if sourceRelease != nil {
			break
		}
	}

	if sourceRelease == nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.ToTrack,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Version %d not found in %s track", req.VersionCode, req.FromTrack),
			Error:        fmt.Errorf("version %d not found in %s track", req.VersionCode, req.FromTrack),
		}, nil
	}

	// 3. Create release for target track
	newRelease := &androidpublisher.TrackRelease{
		Name:         sourceRelease.Name,
		VersionCodes: sourceRelease.VersionCodes,
		Status:       "completed",
		ReleaseNotes: sourceRelease.ReleaseNotes,
	}

	targetTrack := &androidpublisher.Track{
		Track:    req.ToTrack,
		Releases: []*androidpublisher.TrackRelease{newRelease},
	}

	if _, err := c.service.Edits.Tracks.Update(req.PackageName, editID, req.ToTrack, targetTrack).Context(ctx).Do(); err != nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.ToTrack,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Failed to update target track: %s", err),
			Error:        err,
		}, nil
	}

	// 4. Commit the edit, or only check it
	if err := c.finishEdit(ctx, req.PackageName, editID, req.ValidateOnly); err != nil {
		return &PlayStoreDeploymentResult{
			Success:      false,
			DeploymentID: editID,
			PackageName:  req.PackageName,
			Track:        req.ToTrack,
			VersionCode:  req.VersionCode,
			Message:      err.Error(),
			Error:        err,
		}, nil
	}
	if req.ValidateOnly {
		return &PlayStoreDeploymentResult{
			Success:      true,
			ValidateOnly: true,
			PackageName:  req.PackageName,
			Track:        req.ToTrack,
			VersionCode:  req.VersionCode,
			Message:      fmt.Sprintf("Play accepts version %d on the %s track. Nothing was published", req.VersionCode, req.ToTrack),
		}, nil
	}
	committed = true

	c.logger.Info("Successfully promoted release",
		"packageName", req.PackageName,
		"versionCode", req.VersionCode,
		"fromTrack", req.FromTrack,
		"toTrack", req.ToTrack,
	)

	return &PlayStoreDeploymentResult{
		Success:      true,
		DeploymentID: editID,
		PackageName:  req.PackageName,
		Track:        req.ToTrack,
		VersionCode:  req.VersionCode,
		Message:      fmt.Sprintf("Successfully promoted from %s to %s", req.FromTrack, req.ToTrack),
	}, nil
}

// GetANRs retrieves ANR error issues for a specific package name from Google Play Developer Reporting API.
func (c *GooglePlayClient) GetANRs(ctx context.Context, req GetANRsRequest) ([]PlayStoreANRIssue, error) {
	if c.reportingService == nil {
		return nil, fmt.Errorf("reporting service is not initialized")
	}

	packageName := strings.TrimSpace(req.PackageName)
	if packageName == "" {
		return nil, fmt.Errorf("packageName is required")
	}

	parent := fmt.Sprintf("apps/%s", packageName)

	filter := "errorIssueType = ANR"
	if req.UserPerceivedOnly {
		filter = "errorIssueType = ANR AND isUserPerceived"
	}

	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 5
	} else if pageSize > 50 {
		pageSize = 50
	}

	queryPageSize := pageSize
	if req.ExcludeNonActionable {
		queryPageSize = pageSize * 3
		if queryPageSize > 50 {
			queryPageSize = 50
		}
	}

	orderBy := strings.TrimSpace(req.OrderBy)
	if orderBy == "" {
		orderBy = "errorReportCount desc"
	}

	c.logger.Debug("Fetching ANR error issues",
		"packageName", packageName,
		"filter", filter,
		"orderBy", orderBy,
		"pageSize", pageSize,
		"excludeNonActionable", req.ExcludeNonActionable,
	)

	call := c.reportingService.Vitals.Errors.Issues.Search(parent).
		Filter(filter).
		OrderBy(orderBy).
		PageSize(queryPageSize)

	if req.IncludeSampleReport {
		call = call.SampleErrorReportLimit(1)
	}

	resp, err := call.Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("failed to search ANR issues for %s: %w", packageName, err)
	}

	var issues []PlayStoreANRIssue
	for _, issue := range resp.ErrorIssues {
		var annotations []PlayStoreIssueAnnotation
		isNonActionable := false
		for _, a := range issue.Annotations {
			annotations = append(annotations, PlayStoreIssueAnnotation{
				Title:    a.Title,
				Category: a.Category,
				Body:     a.Body,
			})
			if strings.EqualFold(a.Title, "Main thread idle") {
				isNonActionable = true
			}
		}

		if req.ExcludeNonActionable && isNonActionable {
			continue
		}

		parts := strings.Split(issue.Name, "/")
		issueID := parts[len(parts)-1]

		var distinctUsersPercent string
		if issue.DistinctUsersPercent != nil {
			distinctUsersPercent = issue.DistinctUsersPercent.Value
		}

		var firstVersion, lastVersion string
		if issue.FirstAppVersion != nil {
			firstVersion = fmt.Sprintf("%d", issue.FirstAppVersion.VersionCode)
		}
		if issue.LastAppVersion != nil {
			lastVersion = fmt.Sprintf("%d", issue.LastAppVersion.VersionCode)
		}

		var sampleReportText string
		if req.IncludeSampleReport {
			repResp, repErr := c.reportingService.Vitals.Errors.Reports.Search(parent).
				Filter(fmt.Sprintf("errorIssueId = %s", issueID)).
				PageSize(1).
				Context(ctx).
				Do()
			if repErr == nil && len(repResp.ErrorReports) > 0 {
				sampleReportText = repResp.ErrorReports[0].ReportText
			}
		}

		issues = append(issues, PlayStoreANRIssue{
			IssueID:              issueID,
			Name:                 issue.Name,
			Type:                 issue.Type,
			Cause:                issue.Cause,
			Location:             issue.Location,
			DistinctUsers:        issue.DistinctUsers,
			DistinctUsersPercent: distinctUsersPercent,
			ErrorReportCount:     issue.ErrorReportCount,
			IssueURI:             issue.IssueUri,
			FirstAppVersion:      firstVersion,
			LastAppVersion:       lastVersion,
			SampleErrorReport:    sampleReportText,
			Annotations:          annotations,
		})

		if len(issues) >= int(pageSize) {
			break
		}
	}

	return issues, nil
}

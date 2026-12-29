package playstore

// PlayStoreConfig holds configuration for the Google Play Store client.
type PlayStoreConfig struct {
	ServiceAccountKeyPath string
	ApplicationName       string
	DefaultTrack          string
}

// PlayStoreRelease represents a release on a Google Play Store track.
type PlayStoreRelease struct {
	PackageName       string `json:"packageName"`
	Track             string `json:"track"`  // internal, alpha, beta, production
	Status            string `json:"status"` // completed, inProgress, draft, halted
	VersionCode       int64  `json:"versionCode"`
	RolloutPercentage int    `json:"rolloutPercentage"` // 0 to 100
	StartTime         int64  `json:"startTime"`
	CompletedTime     *int64 `json:"completedTime,omitempty"`
}

// PlayStoreDeploymentResult represents the result of a deployment or promotion operation.
type PlayStoreDeploymentResult struct {
	Success      bool   `json:"success"`
	DeploymentID string `json:"deploymentId,omitempty"`
	PackageName  string `json:"packageName"`
	Track        string `json:"track"`
	VersionCode  int64  `json:"versionCode"`
	Message      string `json:"message"`
	ValidateOnly bool   `json:"validateOnly,omitempty"` // Play checked the edit, nothing was published
	Error        error  `json:"-"`
}

// DeployRequest contains parameters for deploying a new binary to a track.
type DeployRequest struct {
	PackageName       string   `json:"packageName"`
	Track             string   `json:"track"`
	APKPath           string   `json:"apkPath"`
	VersionCode       int64    `json:"versionCode"`
	ReleaseNotes      string   `json:"releaseNotes,omitempty"`
	RolloutPercentage float64  `json:"rolloutPercentage,omitempty"` // 0.0 to 1.0 (default 1.0)
	SymbolFiles       []string `json:"symbolFiles,omitempty"`       // mapping.txt and/or native symbols .zip
	ValidateOnly      bool     `json:"validateOnly,omitempty"`
}

// PromoteRequest contains parameters for promoting a release from one track to another.
type PromoteRequest struct {
	PackageName  string `json:"packageName"`
	FromTrack    string `json:"fromTrack"`
	ToTrack      string `json:"toTrack"`
	VersionCode  int64  `json:"versionCode"`
	ValidateOnly bool   `json:"validateOnly,omitempty"`
}

// ReleasesSummary contains summary statistics for releases.
type ReleasesSummary struct {
	TotalReleases     int `json:"totalReleases"`
	ActiveReleases    int `json:"activeReleases"`
	CompletedReleases int `json:"completedReleases"`
}

// ReleasesResponse is the formatted JSON response returned by the get_releases tool.
type ReleasesResponse struct {
	PackageName string             `json:"packageName"`
	Releases    []PlayStoreRelease `json:"releases"`
	Summary     ReleasesSummary    `json:"summary"`
	LastUpdate  string             `json:"lastUpdate"`
}

// PlayStoreIssueAnnotation represents guidance or insight annotations for an error issue.
type PlayStoreIssueAnnotation struct {
	Title    string `json:"title,omitempty"`
	Category string `json:"category,omitempty"`
	Body     string `json:"body,omitempty"`
}

// PlayStoreANRIssue represents an Application Not Responding (ANR) error issue from Android Vitals.
type PlayStoreANRIssue struct {
	IssueID              string                     `json:"issueId"`
	Name                 string                     `json:"name"`
	Type                 string                     `json:"type"`
	Cause                string                     `json:"cause"`
	Location             string                     `json:"location"`
	DistinctUsers        int64                      `json:"distinctUsers"`
	DistinctUsersPercent string                     `json:"distinctUsersPercent,omitempty"`
	ErrorReportCount     int64                      `json:"errorReportCount"`
	IssueURI             string                     `json:"issueUri"`
	FirstAppVersion      string                     `json:"firstAppVersion,omitempty"`
	LastAppVersion       string                     `json:"lastAppVersion,omitempty"`
	SampleErrorReport    string                     `json:"sampleErrorReport,omitempty"`
	Annotations          []PlayStoreIssueAnnotation `json:"annotations,omitempty"`
}

// GetANRsRequest contains parameters for fetching ANR error issues.
type GetANRsRequest struct {
	PackageName          string `json:"packageName"`
	PageSize             int64  `json:"pageSize,omitempty"`
	UserPerceivedOnly    bool   `json:"userPerceivedOnly"`
	ExcludeNonActionable bool   `json:"excludeNonActionable,omitempty"`
	OrderBy              string `json:"orderBy,omitempty"`
	IncludeSampleReport  bool   `json:"includeSampleReport,omitempty"`
}

// ANRsResponse is the formatted JSON response returned by the get_anrs tool.
type ANRsResponse struct {
	PackageName string              `json:"packageName"`
	TotalIssues int                 `json:"totalIssues"`
	Filter      string              `json:"filter"`
	OrderBy     string              `json:"orderBy"`
	Issues      []PlayStoreANRIssue `json:"issues"`
	LastUpdate  string              `json:"lastUpdate"`
}

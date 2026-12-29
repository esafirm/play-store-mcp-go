package playstore

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/api/androidpublisher/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/playdeveloperreporting/v1beta1"
)

// ConsoleClient covers the Play Console areas beyond deploy/promote:
// tracks and rollout, testers, reviews, vitals, store listing and monetization.
type ConsoleClient interface {
	ListTracks(ctx context.Context, packageName string) ([]*androidpublisher.Track, error)
	UpdateRollout(ctx context.Context, req RolloutRequest) (*androidpublisher.Track, error)
	UpdateReleaseNotes(ctx context.Context, req ReleaseNotesRequest) (*androidpublisher.Track, error)
	GetTesters(ctx context.Context, packageName, track string) (*androidpublisher.Testers, error)
	SetTesters(ctx context.Context, packageName, track string, googleGroups []string) (*androidpublisher.Testers, error)

	ListReviews(ctx context.Context, req ListReviewsRequest) (*ReviewsPage, error)
	ReplyToReview(ctx context.Context, packageName, reviewID, text string) (string, error)

	QueryVitals(ctx context.Context, req VitalsQueryRequest) (*VitalsQueryResult, error)
	SearchErrorIssues(ctx context.Context, req ErrorIssuesRequest) ([]PlayStoreANRIssue, error)

	GetStoreListings(ctx context.Context, packageName, language string) (*StoreListings, error)
	UpdateStoreListing(ctx context.Context, req UpdateListingRequest) (*androidpublisher.Listing, error)
	ListListingImages(ctx context.Context, packageName, language, imageType string) ([]*androidpublisher.Image, error)
	UploadListingImage(ctx context.Context, req UploadImageRequest) (*androidpublisher.Image, error)

	ListSubscriptions(ctx context.Context, packageName string, showArchived bool) ([]*androidpublisher.Subscription, error)
	ListOneTimeProducts(ctx context.Context, packageName string) ([]*androidpublisher.OneTimeProduct, error)

	ListApps(ctx context.Context) ([]AccessibleApp, error)
	UploadSymbolFile(ctx context.Context, packageName string, versionCode int64, path string) (*androidpublisher.DeobfuscationFile, error)
	UpdateAppDetails(ctx context.Context, packageName string, details *androidpublisher.AppDetails) (*androidpublisher.AppDetails, error)
	UpdateDataSafety(ctx context.Context, packageName, csvPath string) error
	CreateTrack(ctx context.Context, packageName, track string) (*androidpublisher.Track, error)
}

// RolloutRequest changes the rollout state of a release already on a track.
type RolloutRequest struct {
	PackageName  string
	Track        string
	VersionCode  int64
	Action       string  // set, halt, resume, complete
	UserFraction float64 // for set (required) and resume (optional), 0 < f < 1
	ValidateOnly bool    // check with Play, publish nothing
}

// ReleaseNotesRequest replaces release notes of a release on a track, per language.
type ReleaseNotesRequest struct {
	PackageName string
	Track       string
	VersionCode int64
	Notes       []*androidpublisher.LocalizedText
}

// ListReviewsRequest filters reviews. Star and reply filters run client-side.
type ListReviewsRequest struct {
	PackageName         string
	MaxResults          int64
	PageToken           string
	TranslationLanguage string
	MinStars            int64
	MaxStars            int64
	UnrepliedOnly       bool
}

// PlayStoreReview is a flattened review with the latest user comment and developer reply.
type PlayStoreReview struct {
	ReviewID         string `json:"reviewId"`
	AuthorName       string `json:"authorName,omitempty"`
	StarRating       int64  `json:"starRating"`
	Text             string `json:"text"`
	OriginalText     string `json:"originalText,omitempty"`
	Language         string `json:"language,omitempty"`
	AppVersionCode   int64  `json:"appVersionCode,omitempty"`
	AppVersionName   string `json:"appVersionName,omitempty"`
	Device           string `json:"device,omitempty"`
	AndroidOSVersion int64  `json:"androidOsVersion,omitempty"`
	ThumbsUp         int64  `json:"thumbsUp,omitempty"`
	LastModified     string `json:"lastModified,omitempty"`
	DeveloperReply   string `json:"developerReply,omitempty"`
	RepliedAt        string `json:"repliedAt,omitempty"`
}

// ReviewsPage is one page of reviews plus the token for the next page.
type ReviewsPage struct {
	Reviews       []PlayStoreReview `json:"reviews"`
	NextPageToken string            `json:"nextPageToken,omitempty"`
}

// VitalsQueryRequest queries one Android Vitals metric set with a daily timeline.
type VitalsQueryRequest struct {
	PackageName string
	MetricSet   string // crashRate, anrRate, slowStartRate, ...
	Days        int
	Metrics     []string
	Dimensions  []string
	Filter      string
	PageSize    int64
}

// VitalsRow is one aggregated row of a vitals query.
type VitalsRow struct {
	Date       string            `json:"date"`
	Dimensions map[string]string `json:"dimensions,omitempty"`
	Metrics    map[string]string `json:"metrics"`
}

// VitalsQueryResult is the flattened response of a vitals query.
type VitalsQueryResult struct {
	PackageName   string      `json:"packageName"`
	MetricSet     string      `json:"metricSet"`
	From          string      `json:"from"`
	To            string      `json:"to"`
	Metrics       []string    `json:"metrics"`
	Dimensions    []string    `json:"dimensions,omitempty"`
	Rows          []VitalsRow `json:"rows"`
	NextPageToken string      `json:"nextPageToken,omitempty"`
}

// ErrorIssuesRequest searches Android Vitals error clusters of any type.
type ErrorIssuesRequest struct {
	PackageName string
	ErrorType   string // CRASH, ANR, NON_FATAL; empty means all
	VersionCode int64
	PageSize    int64
	OrderBy     string
}

// StoreListings holds the app details and its localized store listings.
type StoreListings struct {
	Details  *androidpublisher.AppDetails `json:"details,omitempty"`
	Listings []*androidpublisher.Listing  `json:"listings"`
}

// UpdateListingRequest patches one localized listing. Empty fields are left unchanged.
type UpdateListingRequest struct {
	PackageName      string
	Language         string
	Title            string
	ShortDescription string
	FullDescription  string
	Video            string
}

// UploadImageRequest uploads one store listing image.
type UploadImageRequest struct {
	PackageName     string
	Language        string
	ImageType       string
	ImagePath       string
	ReplaceExisting bool
}

// metricSets maps the short metric set name to its API resource and default metrics.
var metricSets = map[string]struct {
	resource string
	metrics  []string
}{
	"crashRate":                   {"crashRateMetricSet", []string{"crashRate", "userPerceivedCrashRate", "distinctUsers"}},
	"anrRate":                     {"anrRateMetricSet", []string{"anrRate", "userPerceivedAnrRate", "distinctUsers"}},
	"slowStartRate":               {"slowStartRateMetricSet", []string{"slowStartRate", "distinctUsers"}},
	"slowRenderingRate":           {"slowRenderingRateMetricSet", []string{"slowRenderingRate20Fps", "slowRenderingRate30Fps", "distinctUsers"}},
	"excessiveWakeupRate":         {"excessiveWakeupRateMetricSet", []string{"excessiveWakeupRate", "distinctUsers"}},
	"stuckBackgroundWakelockRate": {"stuckBackgroundWakelockRateMetricSet", []string{"stuckBgWakelockRate", "distinctUsers"}},
	"lmkRate":                     {"lmkRateMetricSet", []string{"userPerceivedLmkRate", "distinctUsers"}},
	"errorCount":                  {"errorCountMetricSet", []string{"errorReportCount", "distinctUsers"}},
}

// MetricSetNames lists the metric sets accepted by QueryVitals.
func MetricSetNames() []string {
	return []string{"crashRate", "anrRate", "slowStartRate", "slowRenderingRate", "excessiveWakeupRate", "stuckBackgroundWakelockRate", "lmkRate", "errorCount"}
}

// ListingImageTypes lists the image types accepted by the listing image tools.
var ListingImageTypes = []string{"phoneScreenshots", "sevenInchScreenshots", "tenInchScreenshots", "tvScreenshots", "wearScreenshots", "icon", "featureGraphic", "tvBanner"}

const reportingEndpoint = "https://playdeveloperreporting.googleapis.com/v1beta1/"

// withEdit runs fn inside a fresh edit. When commit is true the edit is committed,
// retrying with changesNotSentForReview if Play asks for it. Otherwise it is deleted.
func (c *GooglePlayClient) withEdit(ctx context.Context, packageName string, commit bool, fn func(editID string) error) error {
	// A newer edit from the same account deletes an open one, so parallel calls would break each other.
	c.editMu.Lock()
	defer c.editMu.Unlock()

	edit, err := c.service.Edits.Insert(packageName, nil).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("failed to create edit for %s: %w", packageName, err)
	}
	editID := edit.Id

	if err := fn(editID); err != nil {
		_ = c.service.Edits.Delete(packageName, editID).Context(ctx).Do()
		return err
	}

	if !commit {
		if err := c.service.Edits.Delete(packageName, editID).Context(ctx).Do(); err != nil {
			c.logger.Warn("Failed to delete read edit", "editId", editID, "error", err)
		}
		return nil
	}

	return c.finishEdit(ctx, packageName, editID, false)
}

// finishEdit commits the edit, or with validateOnly just asks Play to check it.
// Play can refuse changes it will not send to review by itself. Commit retries those with
// changesNotSentForReview, so validation counts them as fine.
func (c *GooglePlayClient) finishEdit(ctx context.Context, packageName, editID string, validateOnly bool) error {
	if validateOnly {
		_, err := c.service.Edits.Validate(packageName, editID).Context(ctx).Do()
		if err != nil && !strings.Contains(err.Error(), "changesNotSentForReview") {
			return fmt.Errorf("validation failed: %w", err)
		}
		return nil
	}

	_, err := c.service.Edits.Commit(packageName, editID).Context(ctx).Do()
	if err == nil {
		return nil
	}
	if !strings.Contains(err.Error(), "changesNotSentForReview") {
		return fmt.Errorf("commit failed: %w", err)
	}
	c.logger.Info("Retrying commit with ChangesNotSentForReview=true", "packageName", packageName, "editID", editID)
	if _, err := c.service.Edits.Commit(packageName, editID).ChangesNotSentForReview(true).Context(ctx).Do(); err != nil {
		return fmt.Errorf("commit failed (retry with ChangesNotSentForReview): %w", err)
	}
	return nil
}

// discardEdit deletes an uncommitted edit, even when ctx was cancelled.
func (c *GooglePlayClient) discardEdit(ctx context.Context, packageName, editID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := c.service.Edits.Delete(packageName, editID).Context(ctx).Do(); err != nil {
		c.logger.Warn("Failed to delete edit", "editId", editID, "error", err)
	}
}

// ListTracks returns every track with its full releases (notes, fractions, country targeting).
func (c *GooglePlayClient) ListTracks(ctx context.Context, packageName string) ([]*androidpublisher.Track, error) {
	var tracks []*androidpublisher.Track
	err := c.withEdit(ctx, packageName, false, func(editID string) error {
		resp, err := c.service.Edits.Tracks.List(packageName, editID).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to list tracks: %w", err)
		}
		tracks = resp.Tracks
		return nil
	})
	return tracks, err
}

// UpdateRollout changes the rollout state of one release and commits it.
func (c *GooglePlayClient) UpdateRollout(ctx context.Context, req RolloutRequest) (*androidpublisher.Track, error) {
	var updated *androidpublisher.Track
	err := c.withEdit(ctx, req.PackageName, !req.ValidateOnly, func(editID string) error {
		track, err := c.service.Edits.Tracks.Get(req.PackageName, editID, req.Track).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to get track %s: %w", req.Track, err)
		}
		if err := ApplyRolloutAction(track, req.VersionCode, req.Action, req.UserFraction); err != nil {
			return err
		}
		updated, err = c.service.Edits.Tracks.Update(req.PackageName, editID, req.Track, track).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to update track %s: %w", req.Track, err)
		}
		if req.ValidateOnly {
			return c.finishEdit(ctx, req.PackageName, editID, true)
		}
		return nil
	})
	return updated, err
}

// ApplyRolloutAction mutates the release holding versionCode on the given track.
func ApplyRolloutAction(track *androidpublisher.Track, versionCode int64, action string, fraction float64) error {
	release := findRelease(track, versionCode)
	if release == nil {
		return fmt.Errorf("version %d not found in %s track", versionCode, track.Track)
	}

	validFraction := fraction > 0 && fraction < 1
	switch action {
	case "set":
		if !validFraction {
			return fmt.Errorf("userFraction must be between 0 and 1 (exclusive) for action set, got %v", fraction)
		}
		if release.Status != "inProgress" && release.Status != "halted" {
			return fmt.Errorf("release %d is %s; only inProgress or halted releases can change rollout", versionCode, release.Status)
		}
		release.Status = "inProgress"
		release.UserFraction = fraction
	case "halt":
		if release.Status != "inProgress" {
			return fmt.Errorf("release %d is %s; only inProgress releases can be halted", versionCode, release.Status)
		}
		release.Status = "halted"
	case "resume":
		if release.Status != "halted" {
			return fmt.Errorf("release %d is %s; only halted releases can be resumed", versionCode, release.Status)
		}
		release.Status = "inProgress"
		if fraction != 0 {
			if !validFraction {
				return fmt.Errorf("userFraction must be between 0 and 1 (exclusive), got %v", fraction)
			}
			release.UserFraction = fraction
		}
	case "complete":
		if release.Status != "inProgress" && release.Status != "halted" {
			return fmt.Errorf("release %d is %s; only inProgress or halted releases can be completed", versionCode, release.Status)
		}
		release.Status = "completed"
		release.UserFraction = 0
		// A track holds one completed release: the one being completed replaces the old one.
		kept := track.Releases[:0]
		for _, r := range track.Releases {
			if r == release || r.Status != "completed" {
				kept = append(kept, r)
			}
		}
		track.Releases = kept
	default:
		return fmt.Errorf("unknown action %q (use set, halt, resume or complete)", action)
	}
	return nil
}

// UpdateReleaseNotes replaces notes for the given languages and keeps the other languages.
func (c *GooglePlayClient) UpdateReleaseNotes(ctx context.Context, req ReleaseNotesRequest) (*androidpublisher.Track, error) {
	var updated *androidpublisher.Track
	err := c.withEdit(ctx, req.PackageName, true, func(editID string) error {
		track, err := c.service.Edits.Tracks.Get(req.PackageName, editID, req.Track).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to get track %s: %w", req.Track, err)
		}
		release := findRelease(track, req.VersionCode)
		if release == nil {
			return fmt.Errorf("version %d not found in %s track", req.VersionCode, req.Track)
		}
		release.ReleaseNotes = MergeReleaseNotes(release.ReleaseNotes, req.Notes)
		updated, err = c.service.Edits.Tracks.Update(req.PackageName, editID, req.Track, track).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to update track %s: %w", req.Track, err)
		}
		return nil
	})
	return updated, err
}

// MergeReleaseNotes overrides existing notes by language and appends new languages.
func MergeReleaseNotes(existing, updates []*androidpublisher.LocalizedText) []*androidpublisher.LocalizedText {
	merged := append([]*androidpublisher.LocalizedText{}, existing...)
	for _, u := range updates {
		replaced := false
		for i, e := range merged {
			if strings.EqualFold(e.Language, u.Language) {
				merged[i] = u
				replaced = true
				break
			}
		}
		if !replaced {
			merged = append(merged, u)
		}
	}
	return merged
}

func findRelease(track *androidpublisher.Track, versionCode int64) *androidpublisher.TrackRelease {
	for _, r := range track.Releases {
		for _, vc := range r.VersionCodes {
			if vc == versionCode {
				return r
			}
		}
	}
	return nil
}

// GetTesters returns the Google Groups that can test a track.
func (c *GooglePlayClient) GetTesters(ctx context.Context, packageName, track string) (*androidpublisher.Testers, error) {
	var testers *androidpublisher.Testers
	err := c.withEdit(ctx, packageName, false, func(editID string) error {
		var err error
		testers, err = c.service.Edits.Testers.Get(packageName, editID, track).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to get testers for %s: %w", track, err)
		}
		return nil
	})
	return testers, err
}

// SetTesters replaces the Google Groups that can test a track.
func (c *GooglePlayClient) SetTesters(ctx context.Context, packageName, track string, googleGroups []string) (*androidpublisher.Testers, error) {
	var testers *androidpublisher.Testers
	err := c.withEdit(ctx, packageName, true, func(editID string) error {
		var err error
		body := &androidpublisher.Testers{GoogleGroups: googleGroups, ForceSendFields: []string{"GoogleGroups"}}
		testers, err = c.service.Edits.Testers.Update(packageName, editID, track, body).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to update testers for %s: %w", track, err)
		}
		return nil
	})
	return testers, err
}

// ListReviews returns one page of reviews. The API only serves reviews from the last week
// that have text, or reviews that were edited during that period.
func (c *GooglePlayClient) ListReviews(ctx context.Context, req ListReviewsRequest) (*ReviewsPage, error) {
	call := c.service.Reviews.List(req.PackageName).Context(ctx)
	if req.MaxResults > 0 {
		call = call.MaxResults(req.MaxResults)
	}
	if req.PageToken != "" {
		call = call.Token(req.PageToken)
	}
	if req.TranslationLanguage != "" {
		call = call.TranslationLanguage(req.TranslationLanguage)
	}
	resp, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("failed to list reviews: %w", err)
	}

	page := &ReviewsPage{Reviews: []PlayStoreReview{}}
	if resp.TokenPagination != nil {
		page.NextPageToken = resp.TokenPagination.NextPageToken
	}
	for _, r := range resp.Reviews {
		review := FlattenReview(r)
		if req.MinStars > 0 && review.StarRating < req.MinStars {
			continue
		}
		if req.MaxStars > 0 && review.StarRating > req.MaxStars {
			continue
		}
		if req.UnrepliedOnly && review.DeveloperReply != "" {
			continue
		}
		page.Reviews = append(page.Reviews, review)
	}
	return page, nil
}

// FlattenReview picks the user comment and the latest developer reply out of a review.
func FlattenReview(r *androidpublisher.Review) PlayStoreReview {
	out := PlayStoreReview{ReviewID: r.ReviewId, AuthorName: r.AuthorName}
	for _, c := range r.Comments {
		if u := c.UserComment; u != nil {
			out.StarRating = u.StarRating
			out.Text = strings.TrimSpace(u.Text)
			out.OriginalText = strings.TrimSpace(u.OriginalText)
			out.Language = u.ReviewerLanguage
			out.AppVersionCode = u.AppVersionCode
			out.AppVersionName = u.AppVersionName
			out.Device = u.Device
			out.AndroidOSVersion = u.AndroidOsVersion
			out.ThumbsUp = u.ThumbsUpCount
			out.LastModified = formatTimestamp(u.LastModified)
		}
		if d := c.DeveloperComment; d != nil {
			out.DeveloperReply = d.Text
			out.RepliedAt = formatTimestamp(d.LastModified)
		}
	}
	return out
}

func formatTimestamp(ts *androidpublisher.Timestamp) string {
	if ts == nil {
		return ""
	}
	return time.Unix(ts.Seconds, ts.Nanos).UTC().Format(time.RFC3339)
}

// ReplyToReview posts or replaces the developer reply on a review.
func (c *GooglePlayClient) ReplyToReview(ctx context.Context, packageName, reviewID, text string) (string, error) {
	resp, err := c.service.Reviews.Reply(packageName, reviewID, &androidpublisher.ReviewsReplyRequest{ReplyText: text}).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("failed to reply to review %s: %w", reviewID, err)
	}
	if resp.Result != nil {
		return resp.Result.ReplyText, nil
	}
	return text, nil
}

// QueryVitals queries a metric set over the last N days that Play has data for.
// It talks to the Reporting API over HTTP because each metric set has its own typed request.
func (c *GooglePlayClient) QueryVitals(ctx context.Context, req VitalsQueryRequest) (*VitalsQueryResult, error) {
	set, ok := metricSets[req.MetricSet]
	if !ok {
		return nil, fmt.Errorf("unknown metricSet %q (use one of %s)", req.MetricSet, strings.Join(MetricSetNames(), ", "))
	}
	if c.httpClient == nil {
		return nil, fmt.Errorf("reporting HTTP client is not initialized")
	}
	resource := fmt.Sprintf("apps/%s/%s", url.PathEscape(req.PackageName), set.resource)

	var info struct {
		FreshnessInfo struct {
			Freshnesses []struct {
				AggregationPeriod string   `json:"aggregationPeriod"`
				LatestEndTime     dateTime `json:"latestEndTime"`
			} `json:"freshnesses"`
		} `json:"freshnessInfo"`
	}
	if err := c.reportingCall(ctx, http.MethodGet, resource, nil, &info); err != nil {
		return nil, err
	}
	var end *dateTime
	for _, f := range info.FreshnessInfo.Freshnesses {
		if f.AggregationPeriod == "DAILY" {
			end = &f.LatestEndTime
			break
		}
	}
	if end == nil {
		return nil, fmt.Errorf("no daily data available for %s", req.MetricSet)
	}

	days := req.Days
	if days <= 0 {
		days = 7
	}
	endDate := time.Date(end.Year, time.Month(end.Month), end.Day, 0, 0, 0, 0, time.UTC)
	startDate := endDate.AddDate(0, 0, -days)
	tz := &timeZone{ID: "America/Los_Angeles"}

	metrics := req.Metrics
	if len(metrics) == 0 {
		metrics = set.metrics
	}
	body := map[string]any{
		"timelineSpec": map[string]any{
			"aggregationPeriod": "DAILY",
			"startTime":         dateTime{Year: startDate.Year(), Month: int(startDate.Month()), Day: startDate.Day(), TimeZone: tz},
			"endTime":           dateTime{Year: endDate.Year(), Month: int(endDate.Month()), Day: endDate.Day(), TimeZone: tz},
		},
		"metrics": metrics,
	}
	if len(req.Dimensions) > 0 {
		body["dimensions"] = req.Dimensions
	}
	if req.Filter != "" {
		body["filter"] = req.Filter
	}
	if req.PageSize > 0 {
		body["pageSize"] = req.PageSize
	}

	var resp struct {
		Rows []struct {
			StartTime  dateTime `json:"startTime"`
			Dimensions []struct {
				Dimension   string `json:"dimension"`
				StringValue string `json:"stringValue"`
				Int64Value  string `json:"int64Value"`
				ValueLabel  string `json:"valueLabel"`
			} `json:"dimensions"`
			Metrics []struct {
				Metric       string `json:"metric"`
				DecimalValue *struct {
					Value string `json:"value"`
				} `json:"decimalValue"`
			} `json:"metrics"`
		} `json:"rows"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := c.reportingCall(ctx, http.MethodPost, resource+":query", body, &resp); err != nil {
		return nil, err
	}

	result := &VitalsQueryResult{
		PackageName:   req.PackageName,
		MetricSet:     req.MetricSet,
		From:          startDate.Format("2006-01-02"),
		To:            endDate.AddDate(0, 0, -1).Format("2006-01-02"),
		Metrics:       metrics,
		Dimensions:    req.Dimensions,
		Rows:          []VitalsRow{},
		NextPageToken: resp.NextPageToken,
	}
	for _, r := range resp.Rows {
		row := VitalsRow{
			Date:    fmt.Sprintf("%04d-%02d-%02d", r.StartTime.Year, r.StartTime.Month, r.StartTime.Day),
			Metrics: map[string]string{},
		}
		for _, d := range r.Dimensions {
			if row.Dimensions == nil {
				row.Dimensions = map[string]string{}
			}
			v := d.StringValue
			if v == "" {
				v = d.Int64Value
			}
			if d.ValueLabel != "" && d.ValueLabel != v {
				v = fmt.Sprintf("%s (%s)", v, d.ValueLabel)
			}
			row.Dimensions[d.Dimension] = v
		}
		for _, m := range r.Metrics {
			if m.DecimalValue != nil {
				row.Metrics[m.Metric] = m.DecimalValue.Value
			}
		}
		result.Rows = append(result.Rows, row)
	}
	return result, nil
}

type timeZone struct {
	ID string `json:"id"`
}

type dateTime struct {
	Year     int       `json:"year"`
	Month    int       `json:"month"`
	Day      int       `json:"day"`
	TimeZone *timeZone `json:"timeZone,omitempty"`
}

func (c *GooglePlayClient) reportingCall(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, reportingEndpoint+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("reporting API %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("reporting API %s %s: HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return json.Unmarshal(data, out)
}

// SearchErrorIssues lists error clusters (crashes, ANRs, non-fatals) from Android Vitals.
func (c *GooglePlayClient) SearchErrorIssues(ctx context.Context, req ErrorIssuesRequest) ([]PlayStoreANRIssue, error) {
	if c.reportingService == nil {
		return nil, fmt.Errorf("reporting service is not initialized")
	}
	var filters []string
	if req.ErrorType != "" {
		filters = append(filters, "errorIssueType = "+req.ErrorType)
	}
	if req.VersionCode > 0 {
		filters = append(filters, fmt.Sprintf("versionCode = %d", req.VersionCode))
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 10
	} else if pageSize > 50 {
		pageSize = 50
	}
	orderBy := req.OrderBy
	if orderBy == "" {
		orderBy = "errorReportCount desc"
	}

	call := c.reportingService.Vitals.Errors.Issues.Search("apps/" + req.PackageName).
		OrderBy(orderBy).
		PageSize(pageSize)
	if len(filters) > 0 {
		call = call.Filter(strings.Join(filters, " AND "))
	}
	resp, err := call.Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("failed to search error issues: %w", err)
	}

	issues := []PlayStoreANRIssue{}
	for _, issue := range resp.ErrorIssues {
		parts := strings.Split(issue.Name, "/")
		out := PlayStoreANRIssue{
			IssueID:          parts[len(parts)-1],
			Name:             issue.Name,
			Type:             issue.Type,
			Cause:            issue.Cause,
			Location:         issue.Location,
			DistinctUsers:    issue.DistinctUsers,
			ErrorReportCount: issue.ErrorReportCount,
			IssueURI:         issue.IssueUri,
		}
		if issue.DistinctUsersPercent != nil {
			out.DistinctUsersPercent = issue.DistinctUsersPercent.Value
		}
		if issue.FirstAppVersion != nil {
			out.FirstAppVersion = fmt.Sprintf("%d", issue.FirstAppVersion.VersionCode)
		}
		if issue.LastAppVersion != nil {
			out.LastAppVersion = fmt.Sprintf("%d", issue.LastAppVersion.VersionCode)
		}
		for _, a := range issue.Annotations {
			out.Annotations = append(out.Annotations, PlayStoreIssueAnnotation{Title: a.Title, Category: a.Category, Body: a.Body})
		}
		issues = append(issues, out)
	}
	return issues, nil
}

// GetStoreListings returns app details and either one language or all localized listings.
func (c *GooglePlayClient) GetStoreListings(ctx context.Context, packageName, language string) (*StoreListings, error) {
	out := &StoreListings{Listings: []*androidpublisher.Listing{}}
	err := c.withEdit(ctx, packageName, false, func(editID string) error {
		details, err := c.service.Edits.Details.Get(packageName, editID).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to get app details: %w", err)
		}
		out.Details = details
		if language != "" {
			listing, err := c.service.Edits.Listings.Get(packageName, editID, language).Context(ctx).Do()
			if err != nil {
				return fmt.Errorf("failed to get %s listing: %w", language, err)
			}
			out.Listings = append(out.Listings, listing)
			return nil
		}
		resp, err := c.service.Edits.Listings.List(packageName, editID).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to list listings: %w", err)
		}
		out.Listings = resp.Listings
		return nil
	})
	return out, err
}

// UpdateStoreListing patches the non-empty fields of one localized listing and commits.
func (c *GooglePlayClient) UpdateStoreListing(ctx context.Context, req UpdateListingRequest) (*androidpublisher.Listing, error) {
	var listing *androidpublisher.Listing
	err := c.withEdit(ctx, req.PackageName, true, func(editID string) error {
		var err error
		body := &androidpublisher.Listing{
			Language:         req.Language,
			Title:            req.Title,
			ShortDescription: req.ShortDescription,
			FullDescription:  req.FullDescription,
			Video:            req.Video,
		}
		listing, err = c.service.Edits.Listings.Patch(req.PackageName, editID, req.Language, body).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to update %s listing: %w", req.Language, err)
		}
		return nil
	})
	return listing, err
}

// ListListingImages lists the images of one type for one language.
func (c *GooglePlayClient) ListListingImages(ctx context.Context, packageName, language, imageType string) ([]*androidpublisher.Image, error) {
	var images []*androidpublisher.Image
	err := c.withEdit(ctx, packageName, false, func(editID string) error {
		resp, err := c.service.Edits.Images.List(packageName, editID, language, imageType).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to list %s images: %w", imageType, err)
		}
		images = resp.Images
		return nil
	})
	return images, err
}

// UploadListingImage uploads an image, optionally removing existing images of that type first.
func (c *GooglePlayClient) UploadListingImage(ctx context.Context, req UploadImageRequest) (*androidpublisher.Image, error) {
	contentType := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg"}[strings.ToLower(filepath.Ext(req.ImagePath))]
	if contentType == "" {
		return nil, fmt.Errorf("unsupported image type %q (use .png, .jpg or .jpeg)", filepath.Ext(req.ImagePath))
	}
	file, err := os.Open(req.ImagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}
	defer file.Close()

	var image *androidpublisher.Image
	err = c.withEdit(ctx, req.PackageName, true, func(editID string) error {
		if req.ReplaceExisting {
			if _, err := c.service.Edits.Images.Deleteall(req.PackageName, editID, req.Language, req.ImageType).Context(ctx).Do(); err != nil {
				return fmt.Errorf("failed to delete existing %s images: %w", req.ImageType, err)
			}
		}
		resp, err := c.service.Edits.Images.Upload(req.PackageName, editID, req.Language, req.ImageType).
			Media(file, googleapi.ContentType(contentType)).
			Context(ctx).
			Do()
		if err != nil {
			return fmt.Errorf("failed to upload image: %w", err)
		}
		image = resp.Image
		return nil
	})
	return image, err
}

// ListSubscriptions returns all subscriptions with their base plans and offers.
func (c *GooglePlayClient) ListSubscriptions(ctx context.Context, packageName string, showArchived bool) ([]*androidpublisher.Subscription, error) {
	subs := []*androidpublisher.Subscription{}
	err := c.service.Monetization.Subscriptions.List(packageName).ShowArchived(showArchived).PageSize(100).
		Pages(ctx, func(resp *androidpublisher.ListSubscriptionsResponse) error {
			subs = append(subs, resp.Subscriptions...)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("failed to list subscriptions: %w", err)
	}
	return subs, nil
}

// ListOneTimeProducts returns all one-time products (in-app products).
func (c *GooglePlayClient) ListOneTimeProducts(ctx context.Context, packageName string) ([]*androidpublisher.OneTimeProduct, error) {
	products := []*androidpublisher.OneTimeProduct{}
	err := c.service.Monetization.Onetimeproducts.List(packageName).PageSize(100).
		Pages(ctx, func(resp *androidpublisher.ListOneTimeProductsResponse) error {
			products = append(products, resp.OneTimeProducts...)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("failed to list one-time products: %w", err)
	}
	return products, nil
}

// AccessibleApp is an app the service account can reach.
type AccessibleApp struct {
	PackageName string `json:"packageName"`
	DisplayName string `json:"displayName"`
}

// ListApps returns every app the service account can reach.
func (c *GooglePlayClient) ListApps(ctx context.Context) ([]AccessibleApp, error) {
	if c.reportingService == nil {
		return nil, fmt.Errorf("reporting service is not initialized")
	}
	apps := []AccessibleApp{}
	err := c.reportingService.Apps.Search().PageSize(1000).
		Pages(ctx, func(resp *playdeveloperreporting.GooglePlayDeveloperReportingV1beta1SearchAccessibleAppsResponse) error {
			for _, a := range resp.Apps {
				apps = append(apps, AccessibleApp{PackageName: a.PackageName, DisplayName: a.DisplayName})
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("failed to list apps: %w", err)
	}
	return apps, nil
}

// UploadSymbolFile attaches a mapping.txt or native symbols .zip to a version already on Play.
func (c *GooglePlayClient) UploadSymbolFile(ctx context.Context, packageName string, versionCode int64, path string) (*androidpublisher.DeobfuscationFile, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("cannot read symbol file: %w", err)
	}
	var uploaded *androidpublisher.DeobfuscationFile
	err := c.withEdit(ctx, packageName, true, func(editID string) error {
		var err error
		uploaded, err = c.uploadSymbols(ctx, packageName, editID, versionCode, path)
		return err
	})
	return uploaded, err
}

// uploadSymbols uploads one symbol file inside an open edit. A .zip holds native symbols,
// anything else is an R8/ProGuard mapping.
func (c *GooglePlayClient) uploadSymbols(ctx context.Context, packageName, editID string, versionCode int64, path string) (*androidpublisher.DeobfuscationFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open symbol file: %w", err)
	}
	defer file.Close()

	symbolType := "proguard"
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		symbolType = "nativeCode"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	resp, err := c.service.Edits.Deobfuscationfiles.Upload(packageName, editID, versionCode, symbolType).
		Media(file, googleapi.ContentType("application/octet-stream")).
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("failed to upload %s symbols for version %d: %w", symbolType, versionCode, err)
	}
	return resp.DeobfuscationFile, nil
}

// UpdateAppDetails patches the contact details and default language. Empty fields are left unchanged.
func (c *GooglePlayClient) UpdateAppDetails(ctx context.Context, packageName string, details *androidpublisher.AppDetails) (*androidpublisher.AppDetails, error) {
	var updated *androidpublisher.AppDetails
	err := c.withEdit(ctx, packageName, true, func(editID string) error {
		var err error
		updated, err = c.service.Edits.Details.Patch(packageName, editID, details).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to update app details: %w", err)
		}
		return nil
	})
	return updated, err
}

// UpdateDataSafety replaces the whole data safety form with the answers in a Play Console CSV export.
func (c *GooglePlayClient) UpdateDataSafety(ctx context.Context, packageName, csvPath string) error {
	data, err := os.ReadFile(csvPath)
	if err != nil {
		return fmt.Errorf("failed to read data safety CSV: %w", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return fmt.Errorf("%s is not a valid CSV: %w", csvPath, err)
	}
	if len(rows) < 2 {
		return fmt.Errorf("%s has no answers", csvPath)
	}
	body := &androidpublisher.SafetyLabelsUpdateRequest{SafetyLabels: string(data)}
	if _, err := c.service.Applications.DataSafety(packageName, body).Context(ctx).Do(); err != nil {
		return fmt.Errorf("failed to update data safety form: %w", err)
	}
	return nil
}

// CreateTrack creates a closed testing track, the only type Play lets the API create.
// Names like wear:qa or automotive:qa create a track for that form factor.
func (c *GooglePlayClient) CreateTrack(ctx context.Context, packageName, track string) (*androidpublisher.Track, error) {
	formFactor := "DEFAULT"
	switch prefix, _, _ := strings.Cut(track, ":"); prefix {
	case "wear":
		formFactor = "WEAR"
	case "automotive":
		formFactor = "AUTOMOTIVE"
	}
	var created *androidpublisher.Track
	err := c.withEdit(ctx, packageName, true, func(editID string) error {
		var err error
		body := &androidpublisher.TrackConfig{Track: track, Type: "CLOSED_TESTING", FormFactor: formFactor}
		created, err = c.service.Edits.Tracks.Create(packageName, editID, body).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed to create track %s: %w", track, err)
		}
		return nil
	})
	return created, err
}

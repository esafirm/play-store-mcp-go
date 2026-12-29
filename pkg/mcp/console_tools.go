package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/api/androidpublisher/v3"
)

// PackageInput is the input of tools that only need a package name.
type PackageInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app (e.g. com.example.myapp)"`
}

type UpdateRolloutInput struct {
	PackageName  string  `json:"packageName" jsonschema:"Package name of the app"`
	Track        string  `json:"track,omitempty" jsonschema:"Track holding the release (default: production)"`
	VersionCode  int64   `json:"versionCode" jsonschema:"Version code of the release to change"`
	Action       string  `json:"action" jsonschema:"set (change staged rollout fraction), halt, resume or complete (roll out to 100%)"`
	UserFraction float64 `json:"userFraction,omitempty" jsonschema:"Rollout fraction between 0 and 1 exclusive (e.g. 0.2 for 20%). Required for set, optional for resume"`
	ValidateOnly bool    `json:"validateOnly,omitempty" jsonschema:"Let Play check the change, then discard it. Nothing is published"`
}

type ReleaseNote struct {
	Language string `json:"language" jsonschema:"BCP-47 language tag, e.g. en-US"`
	Text     string `json:"text" jsonschema:"Release notes text, max 500 characters"`
}

type UpdateReleaseNotesInput struct {
	PackageName string        `json:"packageName" jsonschema:"Package name of the app"`
	Track       string        `json:"track" jsonschema:"Track holding the release"`
	VersionCode int64         `json:"versionCode" jsonschema:"Version code of the release"`
	Notes       []ReleaseNote `json:"notes" jsonschema:"Notes per language. Languages not listed keep their current notes"`
}

type TestersInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	Track       string `json:"track" jsonschema:"Testing track, e.g. internal, alpha, beta or a closed testing track name"`
}

type SetTestersInput struct {
	PackageName  string   `json:"packageName" jsonschema:"Package name of the app"`
	Track        string   `json:"track" jsonschema:"Testing track, e.g. internal, alpha, beta or a closed testing track name"`
	GoogleGroups []string `json:"googleGroups" jsonschema:"Full list of Google Group emails allowed to test. Replaces the current list"`
}

type ListReviewsInput struct {
	PackageName         string `json:"packageName" jsonschema:"Package name of the app"`
	MaxResults          int64  `json:"maxResults,omitempty" jsonschema:"Reviews to fetch per page before filtering (default 50, max 100)"`
	PageToken           string `json:"pageToken,omitempty" jsonschema:"nextPageToken from a previous call"`
	TranslationLanguage string `json:"translationLanguage,omitempty" jsonschema:"Translate review text to this language, e.g. en"`
	MinStars            int64  `json:"minStars,omitempty" jsonschema:"Only reviews with at least this many stars (1-5)"`
	MaxStars            int64  `json:"maxStars,omitempty" jsonschema:"Only reviews with at most this many stars (1-5)"`
	UnrepliedOnly       bool   `json:"unrepliedOnly,omitempty" jsonschema:"Only reviews without a developer reply"`
}

type ReplyToReviewInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	ReviewID    string `json:"reviewId" jsonschema:"reviewId from list_reviews"`
	ReplyText   string `json:"replyText" jsonschema:"Reply text, max 350 characters. Replaces any existing reply"`
}

type VitalsMetricsInput struct {
	PackageName string   `json:"packageName" jsonschema:"Package name of the app"`
	MetricSet   string   `json:"metricSet" jsonschema:"One of: crashRate, anrRate, slowStartRate, slowRenderingRate, excessiveWakeupRate, stuckBackgroundWakelockRate, lmkRate, errorCount"`
	Days        int      `json:"days,omitempty" jsonschema:"Number of days ending at the latest day with data (default 7)"`
	Metrics     []string `json:"metrics,omitempty" jsonschema:"Metrics to return. Defaults to the main rate and distinctUsers. Rolling averages like crashRate7dUserWeighted also work"`
	Dimensions  []string `json:"dimensions,omitempty" jsonschema:"Break down by dimensions, e.g. versionCode, apiLevel, deviceModel, countryCode"`
	Filter      string   `json:"filter,omitempty" jsonschema:"AIP-160 filter on dimensions, e.g. versionCode = 1234"`
	PageSize    int64    `json:"pageSize,omitempty" jsonschema:"Max rows to return"`
}

type ErrorIssuesInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	ErrorType   string `json:"errorType,omitempty" jsonschema:"CRASH, ANR or NON_FATAL. Empty returns all types"`
	VersionCode int64  `json:"versionCode,omitempty" jsonschema:"Only issues seen in this version code"`
	PageSize    int64  `json:"pageSize,omitempty" jsonschema:"Number of issues (default 10, max 50)"`
	OrderBy     string `json:"orderBy,omitempty" jsonschema:"errorReportCount desc (default) or distinctUsers desc"`
}

type StoreListingsInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	Language    string `json:"language,omitempty" jsonschema:"Only this language, e.g. en-US. Empty returns every language"`
}

type UpdateStoreListingInput struct {
	PackageName      string `json:"packageName" jsonschema:"Package name of the app"`
	Language         string `json:"language" jsonschema:"Listing language, e.g. en-US"`
	Title            string `json:"title,omitempty" jsonschema:"App name, max 30 characters"`
	ShortDescription string `json:"shortDescription,omitempty" jsonschema:"Short description, max 80 characters"`
	FullDescription  string `json:"fullDescription,omitempty" jsonschema:"Full description, max 4000 characters"`
	Video            string `json:"video,omitempty" jsonschema:"YouTube promo video URL"`
}

type ListingImagesInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	Language    string `json:"language" jsonschema:"Listing language, e.g. en-US"`
	ImageType   string `json:"imageType" jsonschema:"phoneScreenshots, sevenInchScreenshots, tenInchScreenshots, tvScreenshots, wearScreenshots, icon, featureGraphic or tvBanner"`
}

type UploadListingImageInput struct {
	PackageName     string `json:"packageName" jsonschema:"Package name of the app"`
	Language        string `json:"language" jsonschema:"Listing language, e.g. en-US"`
	ImageType       string `json:"imageType" jsonschema:"phoneScreenshots, sevenInchScreenshots, tenInchScreenshots, tvScreenshots, wearScreenshots, icon, featureGraphic or tvBanner"`
	ImagePath       string `json:"imagePath" jsonschema:"Absolute path to a local .png or .jpg file"`
	ReplaceExisting bool   `json:"replaceExisting,omitempty" jsonschema:"Delete every existing image of this type and language first"`
}

type ListSubscriptionsInput struct {
	PackageName  string `json:"packageName" jsonschema:"Package name of the app"`
	ShowArchived bool   `json:"showArchived,omitempty" jsonschema:"Include archived subscriptions"`
}

type UploadSymbolFileInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	VersionCode int64  `json:"versionCode" jsonschema:"Version code already uploaded to Play"`
	FilePath    string `json:"filePath" jsonschema:"Absolute path to an R8/ProGuard mapping.txt, or a .zip of native debug symbols"`
}

type UpdateAppDetailsInput struct {
	PackageName     string `json:"packageName" jsonschema:"Package name of the app"`
	ContactEmail    string `json:"contactEmail,omitempty" jsonschema:"Public support email"`
	ContactPhone    string `json:"contactPhone,omitempty" jsonschema:"Public support phone number"`
	ContactWebsite  string `json:"contactWebsite,omitempty" jsonschema:"Public website URL"`
	DefaultLanguage string `json:"defaultLanguage,omitempty" jsonschema:"Default listing language, e.g. en-US"`
}

type UpdateDataSafetyInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	CSVPath     string `json:"csvPath" jsonschema:"Absolute path to a filled-in data safety CSV, in the format Play Console exports"`
}

type CreateTrackInput struct {
	PackageName string `json:"packageName" jsonschema:"Package name of the app"`
	Track       string `json:"track" jsonschema:"Name of the new closed testing track. Prefix with wear: or automotive: for those form factors"`
}

func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true}
}

func writes() *mcp.ToolAnnotations {
	destructive := true
	return &mcp.ToolAnnotations{DestructiveHint: &destructive}
}

func errorResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: "Error: " + fmt.Sprintf(format, args...)}},
		IsError: true,
	}
}

func jsonResult(v any, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return errorResult("%s", err), nil, nil
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errorResult("failed to format result: %s", err), nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}

func missing(fields map[string]string) *mcp.CallToolResult {
	var names []string
	for name, value := range fields {
		if strings.TrimSpace(value) == "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	return errorResult("%s required", strings.Join(names, ", "))
}

func tooLong(name, value string, max int) *mcp.CallToolResult {
	if n := utf8.RuneCountInString(value); n > max {
		return errorResult("%s is %d characters, max is %d", name, n, max)
	}
	return nil
}

// RegisterConsoleTools registers the Play Console tools for tracks, testers, reviews,
// vitals, store listing and monetization.
func RegisterConsoleTools(server *mcp.Server, client playstore.ConsoleClient, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}

	// Releases & rollout

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_tracks",
		Description: "List every track with full release details: version codes, status, rollout fraction, release notes and country targeting",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in PackageInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		return jsonResult(client.ListTracks(ctx, in.PackageName))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_rollout",
		Description: "Change a staged rollout: set the rollout fraction, halt, resume, or complete it to 100%. Commits to Play immediately",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateRolloutInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "action": in.Action}); r != nil {
			return r, nil, nil
		}
		if in.VersionCode <= 0 {
			return errorResult("versionCode required"), nil, nil
		}
		track := strings.TrimSpace(in.Track)
		if track == "" {
			track = "production"
		}
		logger.Info("Tool update_rollout called", "packageName", in.PackageName, "track", track, "versionCode", in.VersionCode, "action", in.Action, "userFraction", in.UserFraction, "validateOnly", in.ValidateOnly)
		updated, err := client.UpdateRollout(ctx, playstore.RolloutRequest{
			PackageName:  in.PackageName,
			Track:        track,
			VersionCode:  in.VersionCode,
			Action:       strings.ToLower(strings.TrimSpace(in.Action)),
			UserFraction: in.UserFraction,
			ValidateOnly: in.ValidateOnly,
		})
		if in.ValidateOnly {
			return jsonResult(map[string]any{"validateOnly": true, "message": "Play accepts this change. Nothing was published", "wouldBecome": updated}, err)
		}
		return jsonResult(updated, err)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_release_notes",
		Description: "Replace release notes of a release for the given languages. Commits to Play immediately",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateReleaseNotesInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "track": in.Track}); r != nil {
			return r, nil, nil
		}
		if in.VersionCode <= 0 || len(in.Notes) == 0 {
			return errorResult("versionCode and notes required"), nil, nil
		}
		notes := make([]*androidpublisher.LocalizedText, 0, len(in.Notes))
		for _, n := range in.Notes {
			if r := missing(map[string]string{"notes.language": n.Language}); r != nil {
				return r, nil, nil
			}
			if r := tooLong("notes for "+n.Language, n.Text, 500); r != nil {
				return r, nil, nil
			}
			notes = append(notes, &androidpublisher.LocalizedText{Language: n.Language, Text: n.Text})
		}
		logger.Info("Tool update_release_notes called", "packageName", in.PackageName, "track", in.Track, "versionCode", in.VersionCode)
		return jsonResult(client.UpdateReleaseNotes(ctx, playstore.ReleaseNotesRequest{
			PackageName: in.PackageName,
			Track:       in.Track,
			VersionCode: in.VersionCode,
			Notes:       notes,
		}))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_testers",
		Description: "Get the Google Groups allowed to test a testing track",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in TestersInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "track": in.Track}); r != nil {
			return r, nil, nil
		}
		return jsonResult(client.GetTesters(ctx, in.PackageName, in.Track))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "set_testers",
		Description: "Replace the Google Groups allowed to test a testing track. Commits to Play immediately",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SetTestersInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "track": in.Track}); r != nil {
			return r, nil, nil
		}
		logger.Info("Tool set_testers called", "packageName", in.PackageName, "track", in.Track, "groups", len(in.GoogleGroups))
		return jsonResult(client.SetTesters(ctx, in.PackageName, in.Track, in.GoogleGroups))
	})

	// Reviews

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_reviews",
		Description: "List recent user reviews with rating, text, device, app version and developer reply. Play only returns reviews with text from the last 7 days",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListReviewsInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		maxResults := in.MaxResults
		if maxResults <= 0 {
			maxResults = 50
		} else if maxResults > 100 {
			maxResults = 100
		}
		return jsonResult(client.ListReviews(ctx, playstore.ListReviewsRequest{
			PackageName:         in.PackageName,
			MaxResults:          maxResults,
			PageToken:           in.PageToken,
			TranslationLanguage: in.TranslationLanguage,
			MinStars:            in.MinStars,
			MaxStars:            in.MaxStars,
			UnrepliedOnly:       in.UnrepliedOnly,
		}))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "reply_to_review",
		Description: "Post a public developer reply to a review, replacing any existing reply",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ReplyToReviewInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "reviewId": in.ReviewID, "replyText": in.ReplyText}); r != nil {
			return r, nil, nil
		}
		if r := tooLong("replyText", in.ReplyText, 350); r != nil {
			return r, nil, nil
		}
		logger.Info("Tool reply_to_review called", "packageName", in.PackageName, "reviewId", in.ReviewID)
		text, err := client.ReplyToReview(ctx, in.PackageName, in.ReviewID, in.ReplyText)
		return jsonResult(map[string]string{"reviewId": in.ReviewID, "replyText": text}, err)
	})

	// Vitals & stats

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_vitals_metrics",
		Description: "Daily Android Vitals metrics (crash rate, ANR rate, slow start, slow rendering, wakeups, wakelocks, LMK, error counts) for the latest days Play has data for, optionally broken down by version, API level, device or country",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in VitalsMetricsInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "metricSet": in.MetricSet}); r != nil {
			return r, nil, nil
		}
		if in.Days > 90 {
			in.Days = 90
		}
		return jsonResult(client.QueryVitals(ctx, playstore.VitalsQueryRequest{
			PackageName: in.PackageName,
			MetricSet:   strings.TrimSpace(in.MetricSet),
			Days:        in.Days,
			Metrics:     in.Metrics,
			Dimensions:  in.Dimensions,
			Filter:      in.Filter,
			PageSize:    in.PageSize,
		}))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_error_issues",
		Description: "Top crash, ANR and non-fatal error clusters from Android Vitals, optionally for one version code",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ErrorIssuesInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		errorType := strings.ToUpper(strings.TrimSpace(in.ErrorType))
		if errorType != "" && !slices.Contains([]string{"CRASH", "ANR", "NON_FATAL"}, errorType) {
			return errorResult("errorType must be CRASH, ANR or NON_FATAL"), nil, nil
		}
		return jsonResult(client.SearchErrorIssues(ctx, playstore.ErrorIssuesRequest{
			PackageName: in.PackageName,
			ErrorType:   errorType,
			VersionCode: in.VersionCode,
			PageSize:    in.PageSize,
			OrderBy:     strings.TrimSpace(in.OrderBy),
		}))
	})

	// Store listing

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_store_listings",
		Description: "Get the app's contact details, default language and localized store listings (title, short and full description, video)",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in StoreListingsInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		return jsonResult(client.GetStoreListings(ctx, in.PackageName, strings.TrimSpace(in.Language)))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_store_listing",
		Description: "Update the title, short description, full description or video of one store listing language. Empty fields stay unchanged. Commits to Play immediately and may go to review",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateStoreListingInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "language": in.Language}); r != nil {
			return r, nil, nil
		}
		if in.Title == "" && in.ShortDescription == "" && in.FullDescription == "" && in.Video == "" {
			return errorResult("nothing to update: give title, shortDescription, fullDescription or video"), nil, nil
		}
		for _, check := range []*mcp.CallToolResult{
			tooLong("title", in.Title, 30),
			tooLong("shortDescription", in.ShortDescription, 80),
			tooLong("fullDescription", in.FullDescription, 4000),
		} {
			if check != nil {
				return check, nil, nil
			}
		}
		logger.Info("Tool update_store_listing called", "packageName", in.PackageName, "language", in.Language)
		return jsonResult(client.UpdateStoreListing(ctx, playstore.UpdateListingRequest{
			PackageName:      in.PackageName,
			Language:         in.Language,
			Title:            in.Title,
			ShortDescription: in.ShortDescription,
			FullDescription:  in.FullDescription,
			Video:            in.Video,
		}))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_listing_images",
		Description: "List store listing images (screenshots, icon, feature graphic) of one type and language with their URLs",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListingImagesInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "language": in.Language, "imageType": in.ImageType}); r != nil {
			return r, nil, nil
		}
		if !slices.Contains(playstore.ListingImageTypes, in.ImageType) {
			return errorResult("imageType must be one of %s", strings.Join(playstore.ListingImageTypes, ", ")), nil, nil
		}
		return jsonResult(client.ListListingImages(ctx, in.PackageName, in.Language, in.ImageType))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "upload_listing_image",
		Description: "Upload a store listing image from a local file, optionally replacing all existing images of that type. Commits to Play immediately and may go to review",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UploadListingImageInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "language": in.Language, "imageType": in.ImageType, "imagePath": in.ImagePath}); r != nil {
			return r, nil, nil
		}
		if !slices.Contains(playstore.ListingImageTypes, in.ImageType) {
			return errorResult("imageType must be one of %s", strings.Join(playstore.ListingImageTypes, ", ")), nil, nil
		}
		logger.Info("Tool upload_listing_image called", "packageName", in.PackageName, "language", in.Language, "imageType", in.ImageType, "replaceExisting", in.ReplaceExisting)
		return jsonResult(client.UploadListingImage(ctx, playstore.UploadImageRequest{
			PackageName:     in.PackageName,
			Language:        in.Language,
			ImageType:       in.ImageType,
			ImagePath:       in.ImagePath,
			ReplaceExisting: in.ReplaceExisting,
		}))
	})

	// Monetization (read-only)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_subscriptions",
		Description: "List subscriptions with their base plans, offers, regional prices and listings",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ListSubscriptionsInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		return jsonResult(client.ListSubscriptions(ctx, in.PackageName, in.ShowArchived))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_one_time_products",
		Description: "List one-time products (in-app products) with their purchase options, prices and listings",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in PackageInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		return jsonResult(client.ListOneTimeProducts(ctx, in.PackageName))
	})

	// App setup

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_apps",
		Description: "List every app the service account can access, with package name and title. An app missing here is either not in Play Console yet or not shared with the service account",
		Annotations: readOnly(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		return jsonResult(client.ListApps(ctx))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "upload_symbol_file",
		Description: "Attach an R8/ProGuard mapping.txt or native debug symbols .zip to a version already on Play, so crash and ANR stack traces are readable. Commits to Play immediately",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UploadSymbolFileInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "filePath": in.FilePath}); r != nil {
			return r, nil, nil
		}
		if in.VersionCode <= 0 {
			return errorResult("versionCode required"), nil, nil
		}
		logger.Info("Tool upload_symbol_file called", "packageName", in.PackageName, "versionCode", in.VersionCode)
		return jsonResult(client.UploadSymbolFile(ctx, in.PackageName, in.VersionCode, in.FilePath))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_app_details",
		Description: "Update the public contact email, phone, website or default language of an app. Empty fields stay unchanged. Commits to Play immediately and may go to review",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateAppDetailsInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName}); r != nil {
			return r, nil, nil
		}
		if in.ContactEmail == "" && in.ContactPhone == "" && in.ContactWebsite == "" && in.DefaultLanguage == "" {
			return errorResult("nothing to update: give contactEmail, contactPhone, contactWebsite or defaultLanguage"), nil, nil
		}
		logger.Info("Tool update_app_details called", "packageName", in.PackageName)
		return jsonResult(client.UpdateAppDetails(ctx, in.PackageName, &androidpublisher.AppDetails{
			ContactEmail:    in.ContactEmail,
			ContactPhone:    in.ContactPhone,
			ContactWebsite:  in.ContactWebsite,
			DefaultLanguage: in.DefaultLanguage,
		}))
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_data_safety",
		Description: "Replace the app's whole data safety form with the answers in a CSV. This is a public declaration made in the developer's name, so have the user approve the answers first. Submits to Play immediately",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateDataSafetyInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "csvPath": in.CSVPath}); r != nil {
			return r, nil, nil
		}
		logger.Info("Tool update_data_safety called", "packageName", in.PackageName)
		err := client.UpdateDataSafety(ctx, in.PackageName, in.CSVPath)
		return jsonResult(map[string]string{"packageName": in.PackageName, "message": "Data safety form submitted"}, err)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_track",
		Description: "Create a closed testing track. Add testers with set_testers afterwards. Commits to Play immediately",
		Annotations: writes(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateTrackInput) (*mcp.CallToolResult, any, error) {
		if r := missing(map[string]string{"packageName": in.PackageName, "track": in.Track}); r != nil {
			return r, nil, nil
		}
		logger.Info("Tool create_track called", "packageName", in.PackageName, "track", in.Track)
		return jsonResult(client.CreateTrack(ctx, in.PackageName, strings.TrimSpace(in.Track)))
	})

	logger.Info("Play Console tools registered", "count", 20)
}

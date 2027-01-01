package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"google.golang.org/api/androidpublisher/v3"
)

// recorder answers every call and keeps the last request.
type recorder struct {
	playstore.Client
	console *consoleRecorder
	app     string
	tracks  []string
	anrs    playstore.GetANRsRequest
	deploy  playstore.DeployRequest
	promote playstore.PromoteRequest
	fail    bool
}

func (r *recorder) GetReleases(_ context.Context, app string, tracks []string) ([]playstore.PlayStoreRelease, error) {
	r.app, r.tracks = app, tracks
	return nil, nil
}

func (r *recorder) GetANRs(_ context.Context, req playstore.GetANRsRequest) ([]playstore.PlayStoreANRIssue, error) {
	r.anrs = req
	return nil, nil
}

func (r *recorder) DeployApp(_ context.Context, req playstore.DeployRequest) (*playstore.PlayStoreDeploymentResult, error) {
	r.deploy = req
	return &playstore.PlayStoreDeploymentResult{Success: !r.fail, Message: "deploy result"}, nil
}

func (r *recorder) PromoteRelease(_ context.Context, req playstore.PromoteRequest) (*playstore.PlayStoreDeploymentResult, error) {
	r.promote = req
	return &playstore.PlayStoreDeploymentResult{Success: !r.fail, Message: "promote result"}, nil
}

func cli(r *recorder, line string) (out string, connected bool, err error) {
	var buf bytes.Buffer
	getenv := func(name string) string {
		if name == "PLAY_STORE_DEFAULT_PACKAGE" {
			return "com.default"
		}
		return ""
	}
	err = runCLI(context.Background(), strings.Fields(line), getenv, &buf, func() (*playstore.Service, playstore.ConsoleClient, error) {
		connected = true
		return playstore.NewService(r, nil), r.console, nil
	})
	return buf.String(), connected, err
}

func TestCLIReads(t *testing.T) {
	r := &recorder{}
	if _, _, err := cli(r, "anrs"); err != nil || r.anrs.PackageName != "com.default" || !r.anrs.UserPerceivedOnly || r.anrs.PageSize != 5 {
		t.Errorf("anrs: %v %+v", err, r.anrs)
	}
	if _, _, err := cli(r, "anrs --app com.x --limit 9 --sample --actionable --background --by-users"); err != nil ||
		r.anrs != (playstore.GetANRsRequest{PackageName: "com.x", PageSize: 9, ExcludeNonActionable: true, OrderBy: "distinctUsers desc", IncludeSampleReport: true}) {
		t.Errorf("anrs with options: %v %+v", err, r.anrs)
	}
	if out, _, err := cli(r, "releases --track beta --track qa"); err != nil || r.app != "com.default" || strings.Join(r.tracks, " ") != "beta qa" || !strings.Contains(out, "com.default") {
		t.Errorf("releases: %v %s %v", err, r.app, r.tracks)
	}
}

func TestCLIReleases(t *testing.T) {
	r := &recorder{}
	if _, _, err := cli(r, "deploy --app com.x --track production --version 7 --file a.aab --rollout 10%"); err != nil || *r.deploy.Rollout != 0.1 {
		t.Errorf("deploy: %v %+v", err, r.deploy)
	}
	if _, _, err := cli(r, "promote --app com.x --from beta --to production --version 7 --rollout 1"); err != nil || *r.promote.Rollout != 0.01 {
		t.Errorf("1 must mean 1%%: %v %+v", err, r.promote)
	}
	r = &recorder{fail: true}
	if _, _, err := cli(r, "promote --app com.x --from alpha --to beta --version 7"); err == nil || err.Error() != "promote result" {
		t.Errorf("a failed release must be an error, got %v", err)
	}
	r = &recorder{}
	if _, _, err := cli(r, "promote --app com.x --from beta --to production --version 7"); err == nil || r.promote.PackageName != "" {
		t.Errorf("production without a rollout must be refused, got %v", err)
	}
}

func TestCLIWrongUsage(t *testing.T) {
	for _, line := range []string{
		"nope", "anrs extra", "anrs --nope", "anrs --limit x",
		"deploy --track beta --version 7 --file a.aab", // no default app for a release
		"deploy --app com.x --track beta --file a.aab",
		"promote --app com.x --to beta --version 7",
		"promote --app com.x --from alpha --to beta --version 7 --rollout lots",
	} {
		_, connected, err := cli(&recorder{}, line)
		if !errors.As(err, new(usageError)) || connected {
			t.Errorf("%q: expected a usage error before connecting, got %v", line, err)
		}
	}
	for _, line := range []string{"", "help", "anrs --help"} {
		if out, connected, err := cli(&recorder{}, line); err != nil || connected || !strings.HasPrefix(out, "Usage:") {
			t.Errorf("%q: expected the help, got %v", line, err)
		}
	}
}

// consoleRecorder keeps the last request of the tools that the tests call.
type consoleRecorder struct {
	playstore.ConsoleClient
	reviews playstore.ListReviewsRequest
	rollout playstore.RolloutRequest
	notes   playstore.ReleaseNotesRequest
	testers []string
}

func (c *consoleRecorder) ListReviews(_ context.Context, req playstore.ListReviewsRequest) (*playstore.ReviewsPage, error) {
	c.reviews = req
	return &playstore.ReviewsPage{Reviews: []playstore.PlayStoreReview{{ReviewID: "r1"}}}, nil
}

func (c *consoleRecorder) UpdateRollout(_ context.Context, req playstore.RolloutRequest) (*androidpublisher.Track, error) {
	c.rollout = req
	return nil, errors.New("release is halted")
}

func (c *consoleRecorder) UpdateReleaseNotes(_ context.Context, req playstore.ReleaseNotesRequest) (*androidpublisher.Track, error) {
	c.notes = req
	return &androidpublisher.Track{}, nil
}

func (c *consoleRecorder) SetTesters(_ context.Context, _, _ string, groups []string) (*androidpublisher.Testers, error) {
	c.testers = groups
	return &androidpublisher.Testers{}, nil
}

func TestCLIRunsEveryTool(t *testing.T) {
	console := &consoleRecorder{}
	r := &recorder{console: console}
	out, _, err := cli(r, "list-reviews --max-stars 2 --unreplied-only")
	if err != nil || !strings.Contains(out, `"r1"`) || console.reviews.PackageName != "com.default" || console.reviews.MaxStars != 2 || !console.reviews.UnrepliedOnly {
		t.Errorf("list-reviews: %v %+v %s", err, console.reviews, out)
	}
	if _, _, err := cli(r, "set-testers --app com.x --track qa --google-groups a@x.com --google-groups b@x.com"); err != nil || !slices.Equal(console.testers, []string{"a@x.com", "b@x.com"}) {
		t.Errorf("set-testers: %v %v", err, console.testers)
	}
	if _, _, err := cli(r, `update-release-notes --app com.x --track beta --version-code 7 --notes {"language":"en-US","text":"Faster"}`); err != nil || len(console.notes.Notes) != 1 || console.notes.Notes[0].Text != "Faster" {
		t.Errorf("update-release-notes: %v %+v", err, console.notes)
	}
	if _, _, err := cli(r, "update-rollout --app com.x --version-code 7 --action set --user-fraction 0.2"); err == nil || err.Error() != "release is halted" || console.rollout.UserFraction != 0.2 {
		t.Errorf("a failed tool must be an error: %v %+v", err, console.rollout)
	}
}

func TestCLIToolsCheckTheCommandLineFirst(t *testing.T) {
	for _, line := range []string{
		"update-rollout --version-code 7 --action complete", // no default app for a change
		"set-testers --track qa --google-groups a@x.com",
		"list-reviews --max-stars two",
		"list-reviews extra",
		"update-release-notes --app com.x --track beta --version-code 7 --notes Faster",
		"deploy-app --app com.x", // has its own command
		"update_rollout --app com.x",
	} {
		_, connected, err := cli(&recorder{console: &consoleRecorder{}}, line)
		if !errors.As(err, new(usageError)) || connected {
			t.Errorf("%q: expected a usage error before connecting, got %v", line, err)
		}
	}
	if out, connected, err := cli(&recorder{}, "help update-rollout"); err != nil || connected || !strings.Contains(out, "--user-fraction") || !strings.Contains(out, "--app") {
		t.Errorf("help update-rollout: %v %s", err, out)
	}
}

// A new tool that only reads must be looked at once: does it open an edit?
func TestCLIGroupsEveryTool(t *testing.T) {
	tools, err := listTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var reads []string
	for _, tool := range tools {
		if readOnlyTool(tool) && !slices.Contains(opensEdit, tool.Name) {
			reads = append(reads, tool.Name)
		}
	}
	want := []string{"get_vitals_metrics", "list_apps", "list_one_time_products", "list_reviews", "list_subscriptions", "search_error_issues"}
	if !slices.Equal(reads, want) {
		t.Errorf("tools that never open an edit: got %v, want %v", reads, want)
	}
}

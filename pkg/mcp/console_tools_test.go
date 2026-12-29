package mcp_test

import (
	"context"
	"strings"
	"testing"
	"time"

	playmcp "github.com/esafirm/play-store-mcp-go/pkg/mcp"
	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/api/androidpublisher/v3"
)

// mockConsole embeds the interface so tests only implement the methods they call.
type mockConsole struct {
	playstore.ConsoleClient
	rollout playstore.RolloutRequest
	reviews playstore.ListReviewsRequest
}

func (m *mockConsole) UpdateRollout(ctx context.Context, req playstore.RolloutRequest) (*androidpublisher.Track, error) {
	m.rollout = req
	return &androidpublisher.Track{Track: req.Track}, nil
}

func (m *mockConsole) ListReviews(ctx context.Context, req playstore.ListReviewsRequest) (*playstore.ReviewsPage, error) {
	m.reviews = req
	return &playstore.ReviewsPage{Reviews: []playstore.PlayStoreReview{{ReviewID: "r1", StarRating: 1, Text: "broken"}}}, nil
}

func setupConsoleSession(t *testing.T, console playstore.ConsoleClient) *mcp.ClientSession {
	t.Helper()
	server := playmcp.NewServer(playstore.NewService(&mockClient{}, nil), playmcp.ServerConfig{Console: console}, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	go func() { _ = server.Run(ctx, serverTransport) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		session.Close()
		cancel()
	})
	return session
}

func callText(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func TestConsoleToolsRegistered(t *testing.T) {
	session := setupConsoleSession(t, &mockConsole{})
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	names := map[string]*mcp.Tool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = tool
	}
	for _, name := range []string{
		"list_tracks", "update_rollout", "update_release_notes", "get_testers", "set_testers",
		"list_reviews", "reply_to_review", "get_vitals_metrics", "search_error_issues",
		"get_store_listings", "update_store_listing", "list_listing_images", "upload_listing_image",
		"list_subscriptions", "list_one_time_products", "deploy_app",
		"list_apps", "upload_symbol_file", "update_app_details", "update_data_safety", "create_track",
	} {
		if names[name] == nil {
			t.Errorf("tool %s not registered", name)
		}
	}
	if a := names["list_reviews"].Annotations; a == nil || !a.ReadOnlyHint {
		t.Error("list_reviews should be read-only")
	}
	if a := names["update_rollout"].Annotations; a == nil || a.ReadOnlyHint || a.DestructiveHint == nil || !*a.DestructiveHint {
		t.Error("update_rollout should be marked destructive")
	}
}

func TestConsoleToolsNotRegisteredWithoutClient(t *testing.T) {
	session := setupConsoleSession(t, nil)
	tools, _ := session.ListTools(context.Background(), nil)
	for _, tool := range tools.Tools {
		if tool.Name == "list_tracks" {
			t.Fatal("console tools registered without a console client")
		}
	}
}

func TestUpdateRolloutDefaultsToProduction(t *testing.T) {
	console := &mockConsole{}
	session := setupConsoleSession(t, console)
	_, isErr := callText(t, session, "update_rollout", map[string]any{
		"packageName": "com.example.app", "versionCode": 11, "action": " Halt ",
	})
	if isErr {
		t.Fatal("unexpected error result")
	}
	if console.rollout.Track != "production" || console.rollout.Action != "halt" || console.rollout.VersionCode != 11 {
		t.Errorf("unexpected request: %+v", console.rollout)
	}
}

func TestUpdateRolloutRequiresVersionCode(t *testing.T) {
	session := setupConsoleSession(t, &mockConsole{})
	text, isErr := callText(t, session, "update_rollout", map[string]any{"packageName": "com.example.app", "action": "halt"})
	if !isErr || !strings.Contains(text, "versionCode") {
		t.Errorf("expected versionCode error, got %q", text)
	}
}

func TestListReviewsClampsMaxResults(t *testing.T) {
	console := &mockConsole{}
	session := setupConsoleSession(t, console)
	text, isErr := callText(t, session, "list_reviews", map[string]any{"packageName": "com.example.app", "maxResults": 500, "unrepliedOnly": true})
	if isErr || !strings.Contains(text, `"reviewId": "r1"`) {
		t.Fatalf("unexpected result: %q", text)
	}
	if console.reviews.MaxResults != 100 || !console.reviews.UnrepliedOnly {
		t.Errorf("unexpected request: %+v", console.reviews)
	}
}

func TestReplyToReviewLengthLimit(t *testing.T) {
	session := setupConsoleSession(t, &mockConsole{})
	text, isErr := callText(t, session, "reply_to_review", map[string]any{
		"packageName": "com.example.app", "reviewId": "r1", "replyText": strings.Repeat("a", 351),
	})
	if !isErr || !strings.Contains(text, "max is 350") {
		t.Errorf("expected length error, got %q", text)
	}
}

func TestUpdateStoreListingValidation(t *testing.T) {
	session := setupConsoleSession(t, &mockConsole{})
	text, isErr := callText(t, session, "update_store_listing", map[string]any{"packageName": "com.example.app", "language": "en-US"})
	if !isErr || !strings.Contains(text, "nothing to update") {
		t.Errorf("expected nothing-to-update error, got %q", text)
	}
	text, isErr = callText(t, session, "update_store_listing", map[string]any{"packageName": "com.example.app", "language": "en-US", "title": strings.Repeat("x", 31)})
	if !isErr || !strings.Contains(text, "title") {
		t.Errorf("expected title length error, got %q", text)
	}
}

func TestSearchErrorIssuesRejectsUnknownType(t *testing.T) {
	session := setupConsoleSession(t, &mockConsole{})
	text, isErr := callText(t, session, "search_error_issues", map[string]any{"packageName": "com.example.app", "errorType": "oops"})
	if !isErr || !strings.Contains(text, "CRASH, ANR or NON_FATAL") {
		t.Errorf("expected errorType error, got %q", text)
	}
}

func TestUpdateRolloutValidateOnlySaysNothingPublished(t *testing.T) {
	console := &mockConsole{}
	session := setupConsoleSession(t, console)
	text, isErr := callText(t, session, "update_rollout", map[string]any{
		"packageName": "com.example.app", "versionCode": 11, "action": "halt", "validateOnly": true,
	})
	if isErr || !console.rollout.ValidateOnly || !strings.Contains(text, "Nothing was published") {
		t.Errorf("unexpected result %q for request %+v", text, console.rollout)
	}
}

func TestSetupToolsValidateInput(t *testing.T) {
	session := setupConsoleSession(t, &mockConsole{})
	for tool, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"update_app_details": {map[string]any{"packageName": "com.example.app"}, "nothing to update"},
		"upload_symbol_file": {map[string]any{"packageName": "com.example.app", "versionCode": 0, "filePath": "/tmp/mapping.txt"}, "versionCode required"},
	} {
		text, isErr := callText(t, session, tool, tc.args)
		if !isErr || !strings.Contains(text, tc.want) {
			t.Errorf("%s: expected %q, got %q", tool, tc.want, text)
		}
	}
}

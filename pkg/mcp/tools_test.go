package mcp_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	playmcp "github.com/esafirm/play-store-mcp-go/pkg/mcp"
	"github.com/esafirm/play-store-mcp-go/pkg/playstore"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mockClient struct {
	failDeploy  bool
	failPromote bool
	failANRs    bool
}

func (m *mockClient) GetReleases(ctx context.Context, packageName string) ([]playstore.PlayStoreRelease, error) {
	return []playstore.PlayStoreRelease{
		{
			PackageName:       packageName,
			Track:             "internal",
			Status:            "completed",
			VersionCode:       100,
			RolloutPercentage: 100,
		},
		{
			PackageName:       packageName,
			Track:             "alpha",
			Status:            "inProgress",
			VersionCode:       101,
			RolloutPercentage: 25,
		},
	}, nil
}

func (m *mockClient) DeployApp(ctx context.Context, req playstore.DeployRequest) (*playstore.PlayStoreDeploymentResult, error) {
	if m.failDeploy {
		return &playstore.PlayStoreDeploymentResult{
			Success:     false,
			PackageName: req.PackageName,
			Track:       req.Track,
			VersionCode: req.VersionCode,
			Message:     "Upload rejected by Play Console",
			Error:       errors.New("invalid signature"),
		}, nil
	}
	return &playstore.PlayStoreDeploymentResult{
		Success:      true,
		DeploymentID: "deploy-12345",
		PackageName:  req.PackageName,
		Track:        req.Track,
		VersionCode:  req.VersionCode,
		Message:      "Successfully deployed to " + req.Track + " track",
	}, nil
}

func (m *mockClient) PromoteRelease(ctx context.Context, req playstore.PromoteRequest) (*playstore.PlayStoreDeploymentResult, error) {
	if m.failPromote {
		return &playstore.PlayStoreDeploymentResult{
			Success:     false,
			PackageName: req.PackageName,
			Track:       req.ToTrack,
			VersionCode: req.VersionCode,
			Message:     "Version not found in source track",
			Error:       errors.New("version not found"),
		}, nil
	}
	return &playstore.PlayStoreDeploymentResult{
		Success:      true,
		DeploymentID: "promo-99999",
		PackageName:  req.PackageName,
		Track:        req.ToTrack,
		VersionCode:  req.VersionCode,
		Message:      "Successfully promoted from " + req.FromTrack + " to " + req.ToTrack,
	}, nil
}

func (m *mockClient) GetANRs(ctx context.Context, req playstore.GetANRsRequest) ([]playstore.PlayStoreANRIssue, error) {
	if m.failANRs {
		return nil, errors.New("failed to fetch ANRs from Vitals API")
	}
	return []playstore.PlayStoreANRIssue{
		{
			IssueID:          "anr-1",
			Name:             "apps/" + req.PackageName + "/anr-1",
			Type:             "APPLICATION_NOT_RESPONDING",
			Cause:            "Input dispatching timed out",
			Location:         "com.example.MainActivity",
			DistinctUsers:    120,
			ErrorReportCount: 150,
			IssueURI:         "https://play.google.com/console/vitals/anr-1",
		},
	}, nil
}

func setupTestSession(t *testing.T, client playstore.Client) (*mcp.ClientSession, func()) {
	t.Helper()

	if client == nil {
		client = &mockClient{}
	}

	service := playstore.NewService(client, nil)
	server := playmcp.NewServer(service, playmcp.ServerConfig{
		Name:         "test-play-store-mcp",
		Version:      "1.0.0",
		DefaultTrack: "internal",
	}, nil)

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

	serverErrCh := make(chan error, 1)
	go func() {
		serverErrCh <- server.Run(ctx, serverTransport)
	}()

	clientMcp := mcp.NewClient(&mcp.Implementation{
		Name:    "test-client",
		Version: "1.0.0",
	}, nil)

	session, err := clientMcp.Connect(ctx, clientTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("failed to connect client session: %v", err)
	}

	cleanup := func() {
		session.Close()
		cancel()
	}

	return session, cleanup
}

func TestListTools(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	toolsResult, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("failed to list tools: %v", err)
	}

	toolMap := make(map[string]bool)
	for _, tool := range toolsResult.Tools {
		toolMap[tool.Name] = true
	}

	expectedTools := []string{"deploy_app", "promote_release", "get_releases", "get_anrs"}
	for _, name := range expectedTools {
		if !toolMap[name] {
			t.Errorf("expected tool %s not found in server tools list", name)
		}
	}
}

func TestCallGetReleases(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_releases",
		Arguments: map[string]any{
			"packageName": "com.example.testapp",
		},
	})
	if err != nil {
		t.Fatalf("failed to call get_releases: %v", err)
	}

	if result.IsError {
		t.Fatalf("expected success, got error result")
	}

	if len(result.Content) == 0 {
		t.Fatal("expected content in result, got empty")
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", result.Content[0])
	}

	if !strings.Contains(textContent.Text, "com.example.testapp") {
		t.Errorf("expected output to contain packageName, got: %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, `"totalReleases": 2`) {
		t.Errorf("expected output to contain totalReleases: 2, got: %s", textContent.Text)
	}
}

func TestCallGetReleasesEmptyPackageName(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_releases",
		Arguments: map[string]any{
			"packageName": "   ",
		},
	})
	if err != nil {
		t.Fatalf("failed to call get_releases: %v", err)
	}

	if !result.IsError {
		t.Error("expected IsError = true for empty package name")
	}
}

func TestCallDeployApp(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "deploy_app",
		Arguments: map[string]any{
			"packageName":       "com.example.testapp",
			"apkPath":           "/path/to/app.aab",
			"versionCode":       102,
			"releaseNotes":      "Bug fixes and improvements",
			"rolloutPercentage": 0.5,
		},
	})
	if err != nil {
		t.Fatalf("failed to call deploy_app: %v", err)
	}

	if result.IsError {
		t.Fatalf("expected success, got error result")
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", result.Content[0])
	}

	if !strings.Contains(textContent.Text, "🚀 App Deployment Successful") {
		t.Errorf("missing success banner: %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, "deploy-12345") {
		t.Errorf("missing deployment ID: %s", textContent.Text)
	}
}

func TestCallDeployAppFailure(t *testing.T) {
	session, cleanup := setupTestSession(t, &mockClient{failDeploy: true})
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "deploy_app",
		Arguments: map[string]any{
			"packageName": "com.example.testapp",
			"apkPath":     "/path/to/app.apk",
			"versionCode": 102,
		},
	})
	if err != nil {
		t.Fatalf("unexpected call error: %v", err)
	}

	if !result.IsError {
		t.Error("expected IsError = true for failed deploy")
	}

	textContent := result.Content[0].(*mcp.TextContent)
	if !strings.Contains(textContent.Text, "❌ App Deployment Failed") {
		t.Errorf("missing failure banner: %s", textContent.Text)
	}
}

func TestCallPromoteRelease(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "promote_release",
		Arguments: map[string]any{
			"packageName": "com.example.testapp",
			"fromTrack":   "internal",
			"toTrack":     "alpha",
			"versionCode": 100,
		},
	})
	if err != nil {
		t.Fatalf("failed to call promote_release: %v", err)
	}

	if result.IsError {
		t.Fatalf("expected success, got error result")
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", result.Content[0])
	}

	if !strings.Contains(textContent.Text, "⬆️ Release Promotion Successful") {
		t.Errorf("missing success banner: %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, "promo-99999") {
		t.Errorf("missing promotion ID: %s", textContent.Text)
	}
}

func TestCallPromoteReleaseFailure(t *testing.T) {
	session, cleanup := setupTestSession(t, &mockClient{failPromote: true})
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "promote_release",
		Arguments: map[string]any{
			"packageName": "com.example.testapp",
			"fromTrack":   "internal",
			"toTrack":     "alpha",
			"versionCode": 100,
		},
	})
	if err != nil {
		t.Fatalf("unexpected call error: %v", err)
	}

	if !result.IsError {
		t.Error("expected IsError = true for failed promotion")
	}

	textContent := result.Content[0].(*mcp.TextContent)
	if !strings.Contains(textContent.Text, "❌ Release Promotion Failed") {
		t.Errorf("missing failure banner: %s", textContent.Text)
	}
}

func TestCallGetANRs(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_anrs",
		Arguments: map[string]any{
			"packageName":       "com.example.testapp",
			"pageSize":          5,
			"userPerceivedOnly": true,
		},
	})
	if err != nil {
		t.Fatalf("failed to call get_anrs: %v", err)
	}

	if result.IsError {
		t.Fatalf("expected success, got error result")
	}

	if len(result.Content) == 0 {
		t.Fatal("expected content in result, got empty")
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", result.Content[0])
	}

	if !strings.Contains(textContent.Text, "com.example.testapp") {
		t.Errorf("expected output to contain packageName, got: %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, `"totalIssues": 1`) {
		t.Errorf("expected output to contain totalIssues: 1, got: %s", textContent.Text)
	}
	if !strings.Contains(textContent.Text, "anr-1") {
		t.Errorf("expected output to contain issueId anr-1, got: %s", textContent.Text)
	}
}

func TestCallGetANRsEmptyPackageName(t *testing.T) {
	session, cleanup := setupTestSession(t, nil)
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_anrs",
		Arguments: map[string]any{
			"packageName": "   ",
		},
	})
	if err != nil {
		t.Fatalf("failed to call get_anrs: %v", err)
	}

	if !result.IsError {
		t.Error("expected IsError = true for empty package name")
	}
}

func TestCallGetANRsFailure(t *testing.T) {
	session, cleanup := setupTestSession(t, &mockClient{failANRs: true})
	defer cleanup()

	ctx := context.Background()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_anrs",
		Arguments: map[string]any{
			"packageName": "com.example.testapp",
		},
	})
	if err != nil {
		t.Fatalf("unexpected call error: %v", err)
	}

	if !result.IsError {
		t.Error("expected IsError = true for failed ANR fetch")
	}

	textContent := result.Content[0].(*mcp.TextContent)
	if !strings.Contains(textContent.Text, "Error fetching ANRs") {
		t.Errorf("missing error text in output: %s", textContent.Text)
	}
}

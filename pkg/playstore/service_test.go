package playstore

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type mockClient struct {
	releases       []PlayStoreRelease
	releasesErr    error
	deployResult   *PlayStoreDeploymentResult
	deployErr      error
	promoteResult  *PlayStoreDeploymentResult
	promoteErr     error
}

func (m *mockClient) GetReleases(ctx context.Context, packageName string) ([]PlayStoreRelease, error) {
	if m.releasesErr != nil {
		return nil, m.releasesErr
	}
	return m.releases, nil
}

func (m *mockClient) DeployApp(ctx context.Context, req DeployRequest) (*PlayStoreDeploymentResult, error) {
	if m.deployErr != nil {
		return nil, m.deployErr
	}
	return m.deployResult, nil
}

func (m *mockClient) PromoteRelease(ctx context.Context, req PromoteRequest) (*PlayStoreDeploymentResult, error) {
	if m.promoteErr != nil {
		return nil, m.promoteErr
	}
	return m.promoteResult, nil
}

func TestGetReleasesSuccess(t *testing.T) {
	mock := &mockClient{
		releases: []PlayStoreRelease{
			{
				PackageName:       "com.example.app",
				Track:             "internal",
				Status:            "completed",
				VersionCode:       10,
				RolloutPercentage: 100,
			},
			{
				PackageName:       "com.example.app",
				Track:             "beta",
				Status:            "inProgress",
				VersionCode:       11,
				RolloutPercentage: 50,
			},
		},
	}

	service := NewService(mock, nil)
	jsonStr, err := service.GetReleases(context.Background(), "com.example.app")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var resp ReleasesResponse
	if err := json.Unmarshal([]byte(jsonStr), &resp); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}

	if resp.PackageName != "com.example.app" {
		t.Errorf("expected package name com.example.app, got %s", resp.PackageName)
	}
	if resp.Summary.TotalReleases != 2 {
		t.Errorf("expected 2 total releases, got %d", resp.Summary.TotalReleases)
	}
	if resp.Summary.ActiveReleases != 1 {
		t.Errorf("expected 1 active release, got %d", resp.Summary.ActiveReleases)
	}
	if resp.Summary.CompletedReleases != 1 {
		t.Errorf("expected 1 completed release, got %d", resp.Summary.CompletedReleases)
	}
}

func TestGetReleasesValidation(t *testing.T) {
	service := NewService(&mockClient{}, nil)
	_, err := service.GetReleases(context.Background(), "   ")
	if err == nil {
		t.Fatal("expected error for empty packageName, got nil")
	}
}

func TestGetReleasesClientError(t *testing.T) {
	mock := &mockClient{
		releasesErr: errors.New("API connection timeout"),
	}
	service := NewService(mock, nil)
	_, err := service.GetReleases(context.Background(), "com.example.app")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "API connection timeout") {
		t.Errorf("expected error message to contain timeout, got: %s", err.Error())
	}
}

func TestDeployAppDelegation(t *testing.T) {
	mock := &mockClient{
		deployResult: &PlayStoreDeploymentResult{
			Success:      true,
			DeploymentID: "dep-1",
			PackageName:  "com.test",
			Track:        "internal",
			VersionCode:  1,
			Message:      "ok",
		},
	}
	service := NewService(mock, nil)
	res, err := service.DeployApp(context.Background(), DeployRequest{
		PackageName: "com.test",
		Track:       "internal",
		VersionCode: 1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Success || res.DeploymentID != "dep-1" {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestPromoteReleaseDelegation(t *testing.T) {
	mock := &mockClient{
		promoteResult: &PlayStoreDeploymentResult{
			Success:      true,
			DeploymentID: "promo-1",
			PackageName:  "com.test",
			Track:        "alpha",
			VersionCode:  1,
			Message:      "promoted",
		},
	}
	service := NewService(mock, nil)
	res, err := service.PromoteRelease(context.Background(), PromoteRequest{
		PackageName: "com.test",
		FromTrack:   "internal",
		ToTrack:     "alpha",
		VersionCode: 1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Success || res.DeploymentID != "promo-1" {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestFormatDeployResultSuccess(t *testing.T) {
	service := NewService(&mockClient{}, nil)
	res := &PlayStoreDeploymentResult{
		Success:      true,
		DeploymentID: "edit-12345",
		PackageName:  "com.example.app",
		Track:        "internal",
		VersionCode:  42,
		Message:      "Successfully deployed to internal track",
	}

	output := service.FormatDeployResult(res)
	if !strings.Contains(output, "🚀 App Deployment Successful") {
		t.Errorf("missing success header in output: %s", output)
	}
	if !strings.Contains(output, "edit-12345") {
		t.Errorf("missing deployment ID in output: %s", output)
	}
}

func TestFormatDeployResultFailure(t *testing.T) {
	service := NewService(&mockClient{}, nil)
	res := &PlayStoreDeploymentResult{
		Success:      false,
		PackageName:  "com.example.app",
		Track:        "internal",
		VersionCode:  42,
		Message:      "Upload failed",
		Error:        errors.New("invalid apk signature"),
	}

	output := service.FormatDeployResult(res)
	if !strings.Contains(output, "❌ App Deployment Failed") {
		t.Errorf("missing failure header in output: %s", output)
	}
	if !strings.Contains(output, "invalid apk signature") {
		t.Errorf("missing error details in output: %s", output)
	}
}

func TestFormatPromoteResultSuccess(t *testing.T) {
	service := NewService(&mockClient{}, nil)
	res := &PlayStoreDeploymentResult{
		Success:      true,
		DeploymentID: "promo-6789",
		PackageName:  "com.example.app",
		Track:        "alpha",
		VersionCode:  42,
		Message:      "Successfully promoted from internal to alpha",
	}

	output := service.FormatPromoteResult(res, "internal")
	if !strings.Contains(output, "⬆️ Release Promotion Successful") {
		t.Errorf("missing success header in output: %s", output)
	}
	if !strings.Contains(output, "From Track: internal") {
		t.Errorf("missing source track: %s", output)
	}
	if !strings.Contains(output, "To Track: alpha") {
		t.Errorf("missing target track: %s", output)
	}
}

func TestFormatPromoteResultFailure(t *testing.T) {
	service := NewService(&mockClient{}, nil)
	res := &PlayStoreDeploymentResult{
		Success:     false,
		PackageName: "com.example.app",
		Track:       "alpha",
		VersionCode: 42,
		Message:     "Promotion failed: version not found",
		Error:       errors.New("version 42 not found in internal track"),
	}

	output := service.FormatPromoteResult(res, "internal")
	if !strings.Contains(output, "❌ Release Promotion Failed") {
		t.Errorf("missing failure header in output: %s", output)
	}
	if !strings.Contains(output, "version 42 not found in internal track") {
		t.Errorf("missing error details in output: %s", output)
	}
}

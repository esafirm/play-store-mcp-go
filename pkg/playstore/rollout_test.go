package playstore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"google.golang.org/api/androidpublisher/v3"
)

func fraction(f float64) *float64 { return &f }

func TestReleasesNeverOpensAnEdit(t *testing.T) {
	fake, client := newFakePlay(t)
	text, err := NewService(client, nil).GetReleases(context.Background(), "com.example.app")
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != len(DefaultTracks) {
		t.Errorf("expected one request per track, got %v", fake.calls)
	}
	for _, call := range fake.calls {
		if !strings.HasPrefix(call, "GET ") || strings.Contains(call, "/edits") {
			t.Errorf("not read-only: %s", call)
		}
	}
	var resp ReleasesResponse
	if err := json.Unmarshal([]byte(text), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Releases) != 1 || resp.Releases[0].Status != "published" || !slices.Equal(resp.Releases[0].VersionCodes, []int64{12, 13}) {
		t.Errorf("unexpected releases: %s", text)
	}
}

func TestRolloutReachesGooglePlay(t *testing.T) {
	aab := tempFile(t, "app.aab", "bundle")
	cases := []struct {
		name, track string
		rollout     *float64
		status      string // empty when it must be refused
		sent        float64
	}{
		{"staged", "production", fraction(0.1), "inProgress", 0.1},
		{"everyone", "production", fraction(1), "completed", 0},
		{"default on a test track", "internal", nil, "completed", 0},
		{"no rollout on production", "production", nil, "", 0},
		{"no rollout on a form factor's production", "wear:production", nil, "", 0},
		{"10 is not 10%", "production", fraction(10), "", 0},
		{"zero", "internal", fraction(0), "", 0},
		{"negative", "internal", fraction(-0.1), "", 0},
	}
	actions := map[string]func(*Service, string, *float64) (*PlayStoreDeploymentResult, error){
		"deploy": func(s *Service, track string, rollout *float64) (*PlayStoreDeploymentResult, error) {
			return s.DeployApp(context.Background(), DeployRequest{PackageName: "com.example.app", Track: track, APKPath: aab, VersionCode: 7, Rollout: rollout})
		},
		"promote": func(s *Service, track string, rollout *float64) (*PlayStoreDeploymentResult, error) {
			return s.PromoteRelease(context.Background(), PromoteRequest{PackageName: "com.example.app", FromTrack: "beta", ToTrack: track, VersionCode: 7, Rollout: rollout})
		},
	}
	for action, start := range actions {
		for _, c := range cases {
			t.Run(action+"/"+c.name, func(t *testing.T) {
				fake, client := newFakePlay(t)
				res, err := start(NewService(client, nil), c.track, c.rollout)
				if c.status == "" {
					if err == nil || len(fake.calls) > 0 {
						t.Fatalf("expected a refusal before any request, got %v after %v", err, fake.calls)
					}
					return
				}
				if err != nil || !res.Success {
					t.Fatalf("failed: %v %+v", err, res)
				}
				fake.assertPublished(t, true)
				var track androidpublisher.Track
				if err := json.Unmarshal([]byte(fake.bodies["PUT "+editPath+"/e1/tracks/"+c.track]), &track); err != nil {
					t.Fatalf("no update for %s: %v", c.track, fake.calls)
				}
				if got := track.Releases[0]; got.Status != c.status || got.UserFraction != c.sent {
					t.Errorf("sent %s %g", got.Status, got.UserFraction)
				}
			})
		}
	}
}

func TestDeployRefusesAnotherVersion(t *testing.T) {
	for _, name := range []string{"app.aab", "app.apk"} {
		fake, client := newFakePlay(t)
		res, err := client.DeployApp(context.Background(), DeployRequest{PackageName: "com.example.app", Track: "internal", APKPath: tempFile(t, name, "x"), VersionCode: 6})
		if err != nil {
			t.Fatal(err)
		}
		if res.Success || !strings.Contains(res.Message, "version code 7, not 6") {
			t.Errorf("%s: %+v", name, res)
		}
		fake.assertPublished(t, false)
	}
}

func TestReleasesQuotaSaysWhatToDo(t *testing.T) {
	fake, client := newFakePlay(t)
	fake.fail["GET /androidpublisher/v3/applications/com.example.app/tracks/beta/releases"] = "Listing releases quota exceeded."
	_, err := client.GetReleases(context.Background(), "com.example.app", []string{"beta"})
	if err == nil || !strings.Contains(err.Error(), "list_tracks") || !strings.Contains(err.Error(), "quota exceeded") {
		t.Errorf("unexpected error: %v", err)
	}
}

package playstore

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/api/androidpublisher/v3"
	"google.golang.org/api/option"
	"google.golang.org/api/playdeveloperreporting/v1beta1"
)

const editPath = "/androidpublisher/v3/applications/com.example.app/edits"

// fakePlay records every request and answers like Play. fail maps "METHOD path" to an error message.
type fakePlay struct {
	calls  []string
	bodies map[string]string
	fail   map[string]string
}

func newFakePlay(t *testing.T) (*fakePlay, *GooglePlayClient) {
	t.Helper()
	f := &fakePlay{bodies: map[string]string{}, fail: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		if r.URL.Query().Get("changesNotSentForReview") == "true" {
			key += "?changesNotSentForReview"
		}
		body, _ := io.ReadAll(r.Body)
		f.calls = append(f.calls, key)
		f.bodies[key] = string(body)
		w.Header().Set("Content-Type", "application/json")
		if msg := f.fail[key]; msg != "" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"code":400,"message":"`+msg+`"}}`)
			return
		}
		switch {
		case key == "POST "+editPath:
			io.WriteString(w, `{"id":"e1"}`)
		case strings.HasSuffix(r.URL.Path, "/bundles"), strings.HasSuffix(r.URL.Path, "/apks"):
			io.WriteString(w, `{"versionCode":7}`)
		case strings.HasSuffix(r.URL.Path, "/tracks/production/releases"):
			io.WriteString(w, `{"releases":[{"releaseName":"1.2","releaseLifecycleState":"RELEASE_LIFECYCLE_STATE_PUBLISHED","activeArtifacts":[{"versionCode":12},{"versionCode":13}]}]}`)
		case strings.HasSuffix(r.URL.Path, "/releases"):
			io.WriteString(w, `{}`)
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/tracks/"):
			io.WriteString(w, `{"track":"production","releases":[{"versionCodes":["7"],"status":"inProgress","userFraction":0.1}]}`)
		case strings.Contains(r.URL.Path, "/deobfuscationFiles/"):
			io.WriteString(w, `{"deobfuscationFile":{"symbolType":"`+filepath.Base(r.URL.Path)+`"}}`)
		case r.URL.Path == "/v1beta1/apps:search" && r.URL.Query().Get("pageToken") == "":
			io.WriteString(w, `{"apps":[{"packageName":"com.a","displayName":"A"}],"nextPageToken":"p2"}`)
		case r.URL.Path == "/v1beta1/apps:search":
			io.WriteString(w, `{"apps":[{"packageName":"com.b","displayName":"B"}]}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)

	opts := []option.ClientOption{option.WithEndpoint(srv.URL), option.WithHTTPClient(srv.Client())}
	service, err := androidpublisher.NewService(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	reporting, err := playdeveloperreporting.NewService(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	return f, &GooglePlayClient{service: service, reportingService: reporting, logger: slog.New(slog.DiscardHandler)}
}

func (f *fakePlay) called(call string) bool { return slices.Contains(f.calls, call) }

func (f *fakePlay) assertPublished(t *testing.T, want bool) {
	t.Helper()
	committed := f.called("POST "+editPath+"/e1:commit") || f.called("POST "+editPath+"/e1:commit?changesNotSentForReview")
	if committed != want {
		t.Errorf("committed = %v, want %v. Calls: %v", committed, want, f.calls)
	}
	if deleted := f.called("DELETE " + editPath + "/e1"); deleted == want {
		t.Errorf("edit deleted = %v, want %v. Calls: %v", deleted, !want, f.calls)
	}
}

func tempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReleaseActionsPublishOnlyWithoutValidateOnly(t *testing.T) {
	aab := tempFile(t, "app.aab", "bundle")
	actions := map[string]func(c *GooglePlayClient, validateOnly bool) error{
		"deploy": func(c *GooglePlayClient, v bool) error {
			res, _ := c.DeployApp(context.Background(), DeployRequest{PackageName: "com.example.app", Track: "internal", APKPath: aab, VersionCode: 7, ValidateOnly: v})
			if res.ValidateOnly != v {
				t.Errorf("deploy result ValidateOnly = %v, want %v", res.ValidateOnly, v)
			}
			return res.Error
		},
		"promote": func(c *GooglePlayClient, v bool) error {
			res, _ := c.PromoteRelease(context.Background(), PromoteRequest{PackageName: "com.example.app", FromTrack: "internal", ToTrack: "alpha", VersionCode: 7, ValidateOnly: v})
			if res.ValidateOnly != v {
				t.Errorf("promote result ValidateOnly = %v, want %v", res.ValidateOnly, v)
			}
			return res.Error
		},
		"rollout": func(c *GooglePlayClient, v bool) error {
			_, err := c.UpdateRollout(context.Background(), RolloutRequest{PackageName: "com.example.app", Track: "production", VersionCode: 7, Action: "set", UserFraction: 0.5, ValidateOnly: v})
			return err
		},
	}
	for name, action := range actions {
		for _, validateOnly := range []bool{true, false} {
			fake, client := newFakePlay(t)
			if err := action(client, validateOnly); err != nil {
				t.Errorf("%s validateOnly=%v: %v", name, validateOnly, err)
			}
			if got := fake.called("POST " + editPath + "/e1:validate"); got != validateOnly {
				t.Errorf("%s validateOnly=%v: validate called = %v", name, validateOnly, got)
			}
			fake.assertPublished(t, !validateOnly)
		}
	}
}

func TestValidateOnlyReportsPlayErrors(t *testing.T) {
	fake, client := newFakePlay(t)
	req := PromoteRequest{PackageName: "com.example.app", FromTrack: "internal", ToTrack: "alpha", VersionCode: 7, ValidateOnly: true}

	fake.fail["POST "+editPath+"/e1:validate"] = "missing privacy policy"
	res, _ := client.PromoteRelease(context.Background(), req)
	if res.Success || !strings.Contains(res.Message, "missing privacy policy") {
		t.Errorf("unexpected result: %+v", res)
	}

	fake.fail["POST "+editPath+"/e1:validate"] = "Please set changesNotSentForReview to true"
	if res, _ = client.PromoteRelease(context.Background(), req); !res.Success {
		t.Errorf("a commit would retry this error, so validation should pass: %+v", res)
	}
	fake.assertPublished(t, false)
}

func TestCommitRetriesWithChangesNotSentForReview(t *testing.T) {
	fake, client := newFakePlay(t)
	fake.fail["POST "+editPath+"/e1:commit"] = "Please set changesNotSentForReview to true"
	res, _ := client.PromoteRelease(context.Background(), PromoteRequest{PackageName: "com.example.app", FromTrack: "internal", ToTrack: "alpha", VersionCode: 7})
	if !res.Success || !fake.called("POST "+editPath+"/e1:commit?changesNotSentForReview") {
		t.Errorf("expected a successful retry: %+v, calls %v", res, fake.calls)
	}
}

func TestDeployWithSymbolFiles(t *testing.T) {
	fake, client := newFakePlay(t)
	req := DeployRequest{
		PackageName: "com.example.app", Track: "internal", VersionCode: 7,
		APKPath:     tempFile(t, "app.aab", "bundle"),
		SymbolFiles: []string{tempFile(t, "mapping.txt", "a -> b"), tempFile(t, "symbols.zip", "zip")},
	}
	if res, _ := client.DeployApp(context.Background(), req); !res.Success {
		t.Fatalf("deploy failed: %+v", res)
	}
	for _, symbolType := range []string{"proguard", "nativeCode"} {
		if !fake.called("POST /upload" + editPath + "/e1/apks/7/deobfuscationFiles/" + symbolType) {
			t.Errorf("%s symbols not uploaded. Calls: %v", symbolType, fake.calls)
		}
	}

	fake, client = newFakePlay(t)
	req.SymbolFiles = []string{"/no/such/mapping.txt"}
	if res, _ := client.DeployApp(context.Background(), req); res.Success || len(fake.calls) != 0 {
		t.Errorf("a missing symbol file should stop before calling Play: %+v, calls %v", res, fake.calls)
	}
}

func TestUploadSymbolFile(t *testing.T) {
	fake, client := newFakePlay(t)
	got, err := client.UploadSymbolFile(context.Background(), "com.example.app", 7, tempFile(t, "mapping.txt", "a -> b"))
	if err != nil || got.SymbolType != "proguard" {
		t.Fatalf("got %+v, %v", got, err)
	}
	fake.assertPublished(t, true)
}

func TestListAppsReadsEveryPage(t *testing.T) {
	_, client := newFakePlay(t)
	apps, err := client.ListApps(context.Background())
	if err != nil || len(apps) != 2 || apps[0].PackageName != "com.a" || apps[1].DisplayName != "B" {
		t.Errorf("got %+v, %v", apps, err)
	}
}

func TestUpdateAppDetailsSendsOnlyGivenFields(t *testing.T) {
	fake, client := newFakePlay(t)
	if _, err := client.UpdateAppDetails(context.Background(), "com.example.app", &androidpublisher.AppDetails{ContactEmail: "help@example.com"}); err != nil {
		t.Fatal(err)
	}
	if body := strings.TrimSpace(fake.bodies["PATCH "+editPath+"/e1/details"]); body != `{"contactEmail":"help@example.com"}` {
		t.Errorf("unexpected body: %s", body)
	}
	fake.assertPublished(t, true)
}

func TestUpdateDataSafety(t *testing.T) {
	const call = "POST /androidpublisher/v3/applications/com.example.app/dataSafety"
	fake, client := newFakePlay(t)
	if err := client.UpdateDataSafety(context.Background(), "com.example.app", tempFile(t, "ok.csv", "Question ID,Response\nQ1,true\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fake.bodies[call], `Q1,true`) {
		t.Errorf("CSV not sent: %v", fake.bodies)
	}

	fake, client = newFakePlay(t)
	for _, content := range []string{"", "Question ID,Response\n", "a,b\n\"broken"} {
		if err := client.UpdateDataSafety(context.Background(), "com.example.app", tempFile(t, "bad.csv", content)); err == nil {
			t.Errorf("expected an error for CSV %q", content)
		}
	}
	if len(fake.calls) != 0 {
		t.Errorf("bad CSVs should not reach Play: %v", fake.calls)
	}
}

func TestCreateTrackFormFactor(t *testing.T) {
	for track, formFactor := range map[string]string{"qa": "DEFAULT", "wear:qa": "WEAR", "automotive:qa": "AUTOMOTIVE"} {
		fake, client := newFakePlay(t)
		if _, err := client.CreateTrack(context.Background(), "com.example.app", track); err != nil {
			t.Fatal(err)
		}
		body := fake.bodies["POST "+editPath+"/e1/tracks"]
		if !strings.Contains(body, `"formFactor":"`+formFactor+`"`) || !strings.Contains(body, `"type":"CLOSED_TESTING"`) {
			t.Errorf("%s: unexpected body %s", track, body)
		}
		fake.assertPublished(t, true)
	}
}

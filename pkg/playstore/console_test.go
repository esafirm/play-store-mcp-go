package playstore

import (
	"strings"
	"testing"

	"google.golang.org/api/androidpublisher/v3"
)

func productionTrack() *androidpublisher.Track {
	return &androidpublisher.Track{
		Track: "production",
		Releases: []*androidpublisher.TrackRelease{
			{VersionCodes: []int64{10}, Status: "completed"},
			{VersionCodes: []int64{11}, Status: "inProgress", UserFraction: 0.1},
		},
	}
}

func TestApplyRolloutActionSet(t *testing.T) {
	track := productionTrack()
	if err := ApplyRolloutAction(track, 11, "set", 0.5); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r := track.Releases[1]; r.Status != "inProgress" || r.UserFraction != 0.5 {
		t.Errorf("got status %s fraction %v", r.Status, r.UserFraction)
	}
	if err := ApplyRolloutAction(productionTrack(), 11, "set", 1); err == nil {
		t.Error("expected error for fraction 1")
	}
	if err := ApplyRolloutAction(productionTrack(), 10, "set", 0.5); err == nil {
		t.Error("expected error when changing a completed release")
	}
}

func TestApplyRolloutActionHaltResume(t *testing.T) {
	track := productionTrack()
	if err := ApplyRolloutAction(track, 11, "halt", 0); err != nil {
		t.Fatalf("halt: %v", err)
	}
	if track.Releases[1].Status != "halted" {
		t.Fatalf("expected halted, got %s", track.Releases[1].Status)
	}
	if err := ApplyRolloutAction(track, 11, "halt", 0); err == nil {
		t.Error("expected error halting a halted release")
	}
	if err := ApplyRolloutAction(track, 11, "resume", 0.3); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if r := track.Releases[1]; r.Status != "inProgress" || r.UserFraction != 0.3 {
		t.Errorf("got status %s fraction %v", r.Status, r.UserFraction)
	}
}

func TestApplyRolloutActionCompleteDropsOldCompleted(t *testing.T) {
	track := productionTrack()
	if err := ApplyRolloutAction(track, 11, "complete", 0); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if len(track.Releases) != 1 {
		t.Fatalf("expected 1 release, got %d", len(track.Releases))
	}
	if r := track.Releases[0]; r.VersionCodes[0] != 11 || r.Status != "completed" || r.UserFraction != 0 {
		t.Errorf("unexpected release: %+v", r)
	}
}

func TestApplyRolloutActionErrors(t *testing.T) {
	if err := ApplyRolloutAction(productionTrack(), 99, "halt", 0); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected not found error, got %v", err)
	}
	if err := ApplyRolloutAction(productionTrack(), 11, "pause", 0); err == nil {
		t.Error("expected unknown action error")
	}
}

func TestMergeReleaseNotes(t *testing.T) {
	existing := []*androidpublisher.LocalizedText{{Language: "en-US", Text: "old"}, {Language: "id", Text: "lama"}}
	merged := MergeReleaseNotes(existing, []*androidpublisher.LocalizedText{{Language: "en-us", Text: "new"}, {Language: "ja-JP", Text: "新"}})
	if len(merged) != 3 {
		t.Fatalf("expected 3 notes, got %d", len(merged))
	}
	if merged[0].Text != "new" || merged[1].Text != "lama" || merged[2].Language != "ja-JP" {
		t.Errorf("unexpected merge: %+v %+v %+v", merged[0], merged[1], merged[2])
	}
	if existing[0].Text != "old" {
		t.Error("existing slice was mutated")
	}
}

func TestFlattenReview(t *testing.T) {
	r := FlattenReview(&androidpublisher.Review{
		ReviewId:   "r1",
		AuthorName: "Sam",
		Comments: []*androidpublisher.Comment{
			{UserComment: &androidpublisher.UserComment{StarRating: 2, Text: "\tcrashes on start ", AppVersionCode: 11, LastModified: &androidpublisher.Timestamp{Seconds: 0}}},
			{DeveloperComment: &androidpublisher.DeveloperComment{Text: "fixed in 12"}},
		},
	})
	if r.ReviewID != "r1" || r.StarRating != 2 || r.Text != "crashes on start" || r.AppVersionCode != 11 {
		t.Errorf("unexpected review: %+v", r)
	}
	if r.DeveloperReply != "fixed in 12" || r.LastModified != "1970-01-01T00:00:00Z" {
		t.Errorf("unexpected reply fields: %+v", r)
	}
}

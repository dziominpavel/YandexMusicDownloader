package quality

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testTime() time.Time {
	return time.Date(2026, 11, 3, 18, 0, 0, 0, time.Local)
}

func TestJournalRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flac-quality.json")
	now := testTime()

	j := NewJournal(path)
	j.SetAccount(42, true)
	j.Put("1", Entry{
		Status: StatusNoLossless, Codec: "mp3",
		CheckedAt: now, NextCheck: now.Add(NoLosslessTTL),
	})
	j.Begin(now)
	j.Finish(now, 1, nil)
	j.Save()

	loaded := NewJournal(path)
	e, ok := loaded.Get("1")
	if !ok || e.Status != StatusNoLossless || e.Codec != "mp3" {
		t.Fatalf("entry lost after reload: %+v ok=%v", e, ok)
	}
	st := loaded.Status()
	if !st.LastAttempt.Equal(now) || !st.LastCompleted.Equal(now) || st.Found != 1 || st.Error != "" {
		t.Fatalf("status lost after reload: %+v", st)
	}
	if loaded.DueCheck(now.Add(6 * 24 * time.Hour)) {
		t.Fatal("auto-check must not be due before 7 days")
	}
	if !loaded.DueCheck(now.Add(7 * 24 * time.Hour)) {
		t.Fatal("auto-check must be due after 7 days")
	}
}

func TestJournalTTL(t *testing.T) {
	j := NewJournal("")
	now := testTime()
	j.Put("1", Entry{Status: StatusNoLossless, NextCheck: now.Add(NoLosslessTTL)})
	if j.Due("1", now.Add(29*24*time.Hour)) {
		t.Fatal("entry must not be due before its TTL")
	}
	if !j.Due("1", now.Add(NoLosslessTTL)) {
		t.Fatal("entry must be due at its TTL")
	}
	if !j.Due("missing", now) {
		t.Fatal("missing entry must always be due")
	}
}

func TestJournalAccountAndPlusReset(t *testing.T) {
	j := NewJournal("")
	j.SetAccount(1, true)
	j.Put("1", Entry{Status: StatusNoLossless})
	if !j.SetAccount(2, true) {
		t.Fatal("changed uid must reset the journal")
	}
	if _, ok := j.Get("1"); ok {
		t.Fatal("old account entries must be gone")
	}

	j.SetAccount(2, false)
	j.Put("2", Entry{Status: StatusNoLossless})
	if !j.SetAccount(2, true) {
		t.Fatal("false→true Plus transition must reset the journal")
	}
	if _, ok := j.Get("2"); ok {
		t.Fatal("no-lossless entries must be cleared when Plus appears")
	}
	if !j.DueCheck(testTime()) {
		t.Fatal("Plus transition must make the next check due")
	}
}

func TestJournalCorruptIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flac-quality.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	j := NewJournal(path)
	if _, ok := j.Get("1"); ok {
		t.Fatal("corrupt journal must load empty")
	}
}

func TestJournalIgnored(t *testing.T) {
	j := NewJournal("")
	now := testTime()
	path := `c:\music\a.mp3`
	j.Ignore(path, Ignored{TrackID: "123", MatchedTitle: "Song", IgnoredAt: now})
	if !j.IsIgnored(path, "123", 0) {
		t.Fatal("ignored match must be remembered")
	}
	if j.IsIgnored(path, "456", 0) {
		t.Fatal("another candidate must not be ignored")
	}
	if !j.IsIgnored(path, "123", 0) {
		t.Fatal("ignore must not expire")
	}

	j.Ignore(path, Ignored{TrackID: "456", IgnoredAt: now.Add(time.Hour)})
	if !j.IsIgnored(path, "123", 0) || !j.IsIgnored(path, "456", 0) {
		t.Fatal("both ignored candidates must be kept")
	}
	j.Ignore(path, Ignored{TrackID: "123", MatchedTitle: "Updated", IgnoredAt: now.Add(2 * time.Hour)})
	list := j.IgnoredList()
	if len(list) != 2 {
		t.Fatalf("want two ignores, got %+v", list)
	}
	if list[0].TrackID != "123" || list[0].MatchedTitle != "Updated" {
		t.Fatalf("newest ignore must replace the old one: %+v", list)
	}

	d, ok := j.Unignore(path, "123")
	if !ok || d.TrackID != "123" || d.MatchedTitle != "Updated" {
		t.Fatalf("undo must return the stored ignore: %+v ok=%v", d, ok)
	}
	if j.IsIgnored(path, "123", 0) {
		t.Fatal("undone ignore must be gone")
	}
	if !j.IsIgnored(path, "456", 0) {
		t.Fatal("undo must not remove another candidate")
	}
}

func TestJournalIgnoredDurationFingerprint(t *testing.T) {
	path := `c:\music\a.mp3`
	withDuration := func(d int64) *Journal {
		j := NewJournal("")
		j.Ignore(path, Ignored{TrackID: "42", DurationMs: d, IgnoredAt: testTime()})
		return j
	}

	same := withDuration(164000)
	if !same.IsIgnored(path, "42", 164000) {
		t.Fatal("same id and duration must stay ignored")
	}
	if !same.IsIgnored(path, "42", 166000) || !same.IsIgnored(path, "42", 162000) {
		t.Fatal("duration within ±3s must stay ignored")
	}
	if same.IsIgnored(path, "42", 190000) {
		t.Fatal("another duration must no longer be ignored")
	}
	if same.IsIgnored(path, "43", 164000) {
		t.Fatal("another id must not be ignored")
	}

	// Unknown current duration keeps the ID-only match.
	if !same.IsIgnored(path, "42", 0) {
		t.Fatal("unknown current duration must match by id")
	}
	// Legacy records without a stored duration match by id alone.
	legacy := withDuration(0)
	if !legacy.IsIgnored(path, "42", 190000) {
		t.Fatal("legacy ignore without duration must match by id")
	}
}

func TestJournalIgnoresSurvivePlusAndPrune(t *testing.T) {
	j := NewJournal("")
	path := `c:\music\a.mp3`
	j.SetAccount(1, false)
	j.Ignore(path, Ignored{TrackID: "42", IgnoredAt: testTime()})
	if !j.SetAccount(1, true) {
		t.Fatal("false→true Plus transition must reset entries")
	}
	if !j.IsIgnored(path, "42", 0) {
		t.Fatal("Plus transition must keep ignores")
	}
	if !j.SetAccount(2, true) {
		t.Fatal("changed uid must reset the journal")
	}
	if j.IsIgnored(path, "42", 0) {
		t.Fatal("changed uid must clear ignores")
	}

	j.Ignore(path, Ignored{TrackID: "42", IgnoredAt: testTime()})
	j.Prune(map[string]bool{}, map[string]bool{})
	if j.IsIgnored(path, "42", 0) {
		t.Fatal("prune must drop ignores for missing local files")
	}
}

func TestJournalIgnoredPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flac-quality.json")
	now := testTime()
	j := NewJournal(path)
	j.Ignore(`c:\music\a.mp3`, Ignored{
		TrackID: "42", LocalLabel: "Artist - Song.mp3",
		MatchedArtist: "Artist", MatchedTitle: "Song (Remix)",
		DurationMs: 164000, IgnoredAt: now,
	})
	j.Save()

	loaded := NewJournal(path)
	if !loaded.IsIgnored(`c:\music\a.mp3`, "42", 164000) {
		t.Fatal("ignore must survive a reload")
	}
	if loaded.IsIgnored(`c:\music\a.mp3`, "42", 190000) {
		t.Fatal("duration fingerprint must survive a reload")
	}
	list := loaded.IgnoredList()
	if len(list) != 1 || list[0].MatchedTitle != "Song (Remix)" || list[0].DurationMs != 164000 {
		t.Fatalf("ignore metadata lost: %+v", list)
	}
}

func TestJournalMigratesV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flac-quality.json")
	raw := `{
		"version": 1,
		"entries": {
			"file:c:\\music\\a.mp3": {
				"status": "lossless",
				"codec": "flac",
				"match_source": "search",
				"matched_track_id": "42",
				"matched_artist": "Artist",
				"matched_title": "Song"
			}
		},
		"declined": {
			"c:\\music\\a.mp3": {"track_id": "42", "until": "2099-01-01T00:00:00Z"},
			"c:\\music\\old.mp3": {"track_id": "7", "until": "2000-01-01T00:00:00Z"}
		}
	}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	j := NewJournal(path)
	if !j.IsIgnored(`c:\music\a.mp3`, "42", 0) {
		t.Fatal("active v1 rejection must migrate")
	}
	if j.IsIgnored(`c:\music\old.mp3`, "7", 0) {
		t.Fatal("expired v1 rejection must be dropped")
	}
	list := j.IgnoredList()
	if len(list) != 1 || list[0].MatchedArtist != "Artist" || list[0].MatchedTitle != "Song" {
		t.Fatalf("v1 metadata must migrate from the file entry: %+v", list)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `"version":3`) || !strings.Contains(string(saved), `"ignored"`) {
		t.Fatalf("migrated journal must be written as v3 ignored: %s", saved)
	}
}

func TestJournalMigratesV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flac-quality.json")
	raw := `{
		"version": 2,
		"account_uid": 42,
		"has_plus": true,
		"last_completed": "2026-11-03T18:00:00Z",
		"next_check": "2026-11-10T18:00:00Z",
		"entries": {
			"file:c:\\music\\a.mp3": {
				"status": "lossless",
				"codec": "flac",
				"match_source": "search",
				"matched_track_id": "42",
				"matched_artist": "Artist",
				"matched_title": "Song",
				"exact": true
			}
		},
		"declined": {
			"c:\\music\\a.mp3": [
				{"track_id": "42", "local_label": "Artist — Song", "matched_artist": "Artist",
				 "matched_title": "Song", "codec": "flac", "exact": true,
				 "declined_at": "2026-11-02T10:00:00Z"}
			]
		}
	}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	j := NewJournal(path)
	// Legacy v2 rejects have no duration and still match by ID.
	if !j.IsIgnored(`c:\music\a.mp3`, "42", 190000) {
		t.Fatal("v2 rejection must migrate as an ID-only ignore")
	}
	list := j.IgnoredList()
	if len(list) != 1 || list[0].TrackID != "42" || list[0].LocalLabel != "Artist — Song" ||
		list[0].MatchedArtist != "Artist" || list[0].DurationMs != 0 {
		t.Fatalf("v2 ignore metadata lost: %+v", list)
	}
	if _, ok := j.Get("file:" + `c:\music\a.mp3`); !ok {
		t.Fatal("v2 entries must survive migration")
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `"version":3`) || !strings.Contains(string(saved), `"ignored"`) ||
		strings.Contains(string(saved), `"declined"`) {
		t.Fatalf("migrated journal must be written as v3: %s", saved)
	}

	// Reloading the migrated file must keep the ignore active.
	if again := NewJournal(path); !again.IsIgnored(`c:\music\a.mp3`, "42", 0) {
		t.Fatal("migrated ignore must survive a reload")
	}
}

func TestJournalFinishErrorThenSuccess(t *testing.T) {
	j := NewJournal("")
	now := testTime()
	j.Begin(now)
	j.Finish(now, 0, errors.New("boom"))
	st := j.Status()
	if st.Error != "boom" || !st.LastCompleted.IsZero() {
		t.Fatalf("error must not look like a completed check: %+v", st)
	}
	if !j.DueCheck(now.Add(RetryAfterError)) {
		t.Fatal("error must retry after the short TTL")
	}

	j.Finish(now, 2, nil)
	st = j.Status()
	if st.Error != "" || st.Found != 2 || !st.LastCompleted.Equal(now) {
		t.Fatalf("success must clear the error and store the result: %+v", st)
	}
}

func TestDue(t *testing.T) {
	now := testTime()
	if !Due(time.Time{}, now, AutoCheckInterval) {
		t.Fatal("zero date is always due")
	}
	if Due(now.Add(-6*24*time.Hour), now, AutoCheckInterval) {
		t.Fatal("must not be due before the interval")
	}
	if !Due(now.Add(-AutoCheckInterval), now, AutoCheckInterval) {
		t.Fatal("must be due at the interval")
	}
}

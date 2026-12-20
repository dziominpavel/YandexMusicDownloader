package quality

import (
	"path/filepath"
	"testing"

	"yamdl/internal/library"
)

func TestFormatOptions(t *testing.T) {
	cases := []struct {
		codec   string
		convert bool
		ffmpeg  bool
		want    string
	}{
		{"flac", false, false, "FLAC"},
		{"flac-mp4", true, true, "FLAC"},
		{"flac-mp4", true, false, "M4A"},
		{"flac-mp4", false, true, "M4A"},
	}
	for _, c := range cases {
		got := (FormatOptions{ConvertM4A: c.convert, FFmpeg: c.ffmpeg}).FoundFormat(c.codec)
		if got != c.want {
			t.Errorf("FoundFormat(%q, convert=%v, ffmpeg=%v) = %q, want %q",
				c.codec, c.convert, c.ffmpeg, got, c.want)
		}
	}
}

func TestPendingPreselectionAndAlreadyFlac(t *testing.T) {
	now := testTime()
	j := NewJournal("")
	entries := []library.Entry{
		{Path: `c:\music\id.mp3`, Ext: ".mp3", TrackID: "1", Artists: "Artist", Title: "ID Song", Matchable: true},
		{Path: `c:\music\exact.mp3`, Ext: ".mp3", Artists: "Artist", Title: "Exact", Matchable: true},
		{Path: `c:\music\fuzzy.mp3`, Ext: ".mp3", Artists: "Artist", Title: "Fuzzy", Matchable: true},
		{Path: `c:\music\paired.mp3`, Ext: ".mp3", TrackID: "2", Artists: "Artist", Title: "Paired", Matchable: true},
		{Path: `c:\music\paired.flac`, Ext: ".flac", TrackID: "2", Artists: "Artist", Title: "Paired", Matchable: true},
	}
	j.Put("1", Entry{Status: StatusLossless, Codec: "flac", MatchSource: "id"})
	j.Put("file:"+filepath.Join(`c:\music`, "exact.mp3"), Entry{
		Status: StatusLossless, Codec: "flac", MatchSource: "search",
		MatchedTrackID: "42", MatchedArtist: "Artist", MatchedTitle: "Exact",
		MatchedAlbum: "Album", MatchedYear: "2020", Confidence: 100, Exact: true,
	})
	j.Put("file:"+filepath.Join(`c:\music`, "fuzzy.mp3"), Entry{
		Status: StatusLossless, Codec: "flac", MatchSource: "search",
		MatchedTrackID: "43", MatchedArtist: "Artist", MatchedTitle: "Fuzzy!",
		Confidence: 93,
	})

	got := Pending(entries, j, now, FormatOptions{ConvertM4A: true, FFmpeg: true})
	if len(got) != 4 {
		t.Fatalf("want 4 pending items, got %d: %+v", len(got), got)
	}
	byPath := map[string]FoundItem{}
	for _, it := range got {
		byPath[it.Path] = it
	}
	if !byPath[`c:\music\id.mp3`].Selected || byPath[`c:\music\id.mp3`].Confidence != 100 {
		t.Fatalf("ID match must be preselected: %+v", byPath[`c:\music\id.mp3`])
	}
	if !byPath[`c:\music\exact.mp3`].Selected {
		t.Fatalf("exact search match must be preselected: %+v", byPath[`c:\music\exact.mp3`])
	}
	if byPath[`c:\music\fuzzy.mp3`].Selected {
		t.Fatalf("fuzzy search match must not be preselected: %+v", byPath[`c:\music\fuzzy.mp3`])
	}
	if byPath[`c:\music\paired.mp3`].AlreadyFlac != `c:\music\paired.flac` {
		t.Fatalf("existing FLAC must be linked: %+v", byPath[`c:\music\paired.mp3`])
	}
}

func TestPendingIgnoredAlreadyFlacIsSkipped(t *testing.T) {
	now := testTime()
	path := `c:\music\b.mp3`
	flacPath := `c:\music\b.flac`
	j := NewJournal("")
	j.Put("file:"+path, Entry{
		Status: StatusLossless, MatchSource: "search", MatchedTrackID: "42",
	})
	j.Ignore(path, Ignored{TrackID: "42", IgnoredAt: now})
	entries := []library.Entry{
		{Path: path, Ext: ".mp3", Artists: "Artist", Title: "Song", Matchable: true},
		{Path: flacPath, Ext: ".flac", TrackID: "42", Artists: "Artist", Title: "Song", Matchable: true},
	}
	if got := Pending(entries, j, now, FormatOptions{}); len(got) != 0 {
		t.Fatalf("ignored match must hide the existing-FLAC offer too: %+v", got)
	}
}

func TestPendingIgnoredIsSkipped(t *testing.T) {
	now := testTime()
	path := `c:\music\b.mp3`
	j := NewJournal("")
	j.Put("file:"+path, Entry{
		Status: StatusLossless, MatchSource: "search",
		MatchedTrackID: "42", Exact: true,
	})
	j.Ignore(path, Ignored{TrackID: "42", IgnoredAt: now})
	entries := []library.Entry{{Path: path, Ext: ".mp3", Artists: "Artist", Title: "Song", Matchable: true}}
	if got := Pending(entries, j, now, FormatOptions{}); len(got) != 0 {
		t.Fatalf("ignored match must not be pending: %+v", got)
	}
	if _, ok := j.Unignore(path, "42"); !ok {
		t.Fatal("undo must find the ignore")
	}
	if got := Pending(entries, j, now, FormatOptions{}); len(got) != 1 {
		t.Fatalf("undone match must be pending again: %+v", got)
	}
}

func TestPendingDurationMismatchNotSelected(t *testing.T) {
	now := testTime()
	path := `c:\music\bober.mp3`
	entries := []library.Entry{{
		Path: path, Ext: ".mp3", Artists: "SLAVA SKRIPKA", Title: "Бобр",
		Matchable: true, DurationMs: 164000,
	}}
	j := NewJournal("")
	j.Put("file:"+path, Entry{
		Status: StatusLossless, Codec: "flac-mp4", MatchSource: "search",
		MatchedTrackID: "42", MatchedArtist: "SLAVA SKRIPKA", MatchedTitle: "Бобр",
		Confidence: 100, Exact: true, MatchedDurationMs: 250000,
	})

	got := Pending(entries, j, now, FormatOptions{})
	if len(got) != 1 {
		t.Fatalf("want one pending item, got %+v", got)
	}
	it := got[0]
	if it.Selected {
		t.Fatalf("duration mismatch must not be preselected: %+v", it)
	}
	if it.LocalDurationMs != 164000 || it.MatchedDurationMs != 250000 {
		t.Fatalf("durations must reach the UI: %+v", it)
	}

	// A duration within the tolerance keeps the match confident.
	j.Put("file:"+path, Entry{
		Status: StatusLossless, Codec: "flac-mp4", MatchSource: "search",
		MatchedTrackID: "42", MatchedArtist: "SLAVA SKRIPKA", MatchedTitle: "Бобр",
		Confidence: 100, Exact: true, MatchedDurationMs: 165000,
	})
	got = Pending(entries, j, now, FormatOptions{})
	if len(got) != 1 || !got[0].Selected {
		t.Fatalf("close durations must stay preselected: %+v", got)
	}
}

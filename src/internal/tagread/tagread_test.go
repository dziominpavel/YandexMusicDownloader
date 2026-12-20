package tagread

import (
	"path/filepath"
	"testing"
)

func TestReadDuration(t *testing.T) {
	cases := []struct {
		name string
		ext  string
	}{
		{"mp3-id3v24.mp3", ".mp3"},
		{"flac.flac", ".flac"},
		{"mp4-aac.m4a", ".m4a"},
	}
	for _, tc := range cases {
		path := filepath.Join("..", "tagger", "testdata", tc.name)
		got := Read(path, tc.ext)
		if got.DurationMs < 500 || got.DurationMs > 3000 {
			t.Errorf("%s: DurationMs = %d, want about 1000", tc.name, got.DurationMs)
		}
	}
}

func TestReadMissingFileHasZeroDuration(t *testing.T) {
	got := Read(filepath.Join(t.TempDir(), "missing.mp3"), ".mp3")
	if got.DurationMs != 0 {
		t.Fatalf("missing file DurationMs = %d, want 0", got.DurationMs)
	}
}

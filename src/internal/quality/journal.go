// Package quality monitors the local collection for tracks that could be
// upgraded to lossless. It owns the check journal, candidate matching and
// the upgrade orchestration. It knows nothing about Wails.
package quality

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const journalVersion = 3

// Check statuses stored per track (or per local file for search matches).
const (
	StatusLossless    = "lossless"
	StatusNoLossless  = "no_lossless"
	StatusNoMatch     = "no_match"
	StatusUnavailable = "unavailable"
	StatusError       = "error"
)

// TTLs and the auto-check interval. DeclinedTTL survives only to
// approximate the date of v1 rejections during migration.
const (
	NoLosslessTTL     = 30 * 24 * time.Hour
	ErrorTTL          = 24 * time.Hour
	UnavailableTTL    = 90 * 24 * time.Hour
	DeclinedTTL       = 180 * 24 * time.Hour
	AutoCheckInterval = 7 * 24 * time.Hour
	RetryAfterError   = 24 * time.Hour
)

// DurationTolerance is the largest difference between the local file and
// the service track treated as the same recording.
const DurationTolerance = 3 * time.Second

// DurationMismatch reports whether two known durations differ by more than
// DurationTolerance. An unknown duration (<= 0) never mismatches.
func DurationMismatch(aMs, bMs int64) bool {
	if aMs <= 0 || bMs <= 0 {
		return false
	}
	diff := aMs - bMs
	if diff < 0 {
		diff = -diff
	}
	return time.Duration(diff)*time.Millisecond > DurationTolerance
}

// Entry is one probe result. For files with a Yandex ID the map key is
// that ID; for search matches it is "file:" + local path.
type Entry struct {
	Status            string    `json:"status"`
	Codec             string    `json:"codec,omitempty"`
	CheckedAt         time.Time `json:"checked_at,omitempty"`
	NextCheck         time.Time `json:"next_check,omitempty"`
	MatchSource       string    `json:"match_source,omitempty"`
	MatchedTrackID    string    `json:"matched_track_id,omitempty"`
	MatchedArtist     string    `json:"matched_artist,omitempty"`
	MatchedTitle      string    `json:"matched_title,omitempty"`
	MatchedAlbum      string    `json:"matched_album,omitempty"`
	MatchedYear       string    `json:"matched_year,omitempty"`
	Confidence        int       `json:"confidence,omitempty"`
	Exact             bool      `json:"exact,omitempty"`
	MatchedDurationMs int64     `json:"matched_duration_ms,omitempty"`
}

// Ignored remembers a search match the user explicitly ignored. Multiple
// candidates are kept per local file; an ignore never expires by itself
// and stops applying when the service candidate's duration changes.
type Ignored struct {
	TrackID       string    `json:"track_id"`
	LocalLabel    string    `json:"local_label,omitempty"`
	MatchedArtist string    `json:"matched_artist,omitempty"`
	MatchedTitle  string    `json:"matched_title,omitempty"`
	MatchedAlbum  string    `json:"matched_album,omitempty"`
	MatchedYear   string    `json:"matched_year,omitempty"`
	Confidence    int       `json:"confidence,omitempty"`
	Exact         bool      `json:"exact,omitempty"`
	Codec         string    `json:"codec,omitempty"`
	DurationMs    int64     `json:"duration_ms,omitempty"`
	IgnoredAt     time.Time `json:"ignored_at,omitempty"`
}

// IgnoredItem is the settings-window view of one ignored match.
type IgnoredItem struct {
	Path          string    `json:"path"`
	FileName      string    `json:"fileName"`
	LocalLabel    string    `json:"localLabel"`
	TrackID       string    `json:"trackId"`
	MatchedArtist string    `json:"matchedArtist,omitempty"`
	MatchedTitle  string    `json:"matchedTitle,omitempty"`
	Album         string    `json:"album,omitempty"`
	Year          string    `json:"year,omitempty"`
	Confidence    int       `json:"confidence,omitempty"`
	DurationMs    int64     `json:"durationMs,omitempty"`
	IgnoredAt     time.Time `json:"ignoredAt"`
	IgnoredAtText string    `json:"ignoredAtText"`
}

// LastResult is shown by the main window and settings.
type LastResult struct {
	Found int    `json:"found"`
	Error string `json:"error,omitempty"`
}

// Status is a read-only snapshot for the UI.
type Status struct {
	LastAttempt   time.Time
	LastCompleted time.Time
	Found         int
	Error         string
	NextCheck     time.Time
}

type journalDoc struct {
	Version       int                  `json:"version"`
	AccountUID    int64                `json:"account_uid,omitempty"`
	HasPlus       bool                 `json:"has_plus,omitempty"`
	LastAttempt   time.Time            `json:"last_attempt,omitempty"`
	LastCompleted time.Time            `json:"last_completed,omitempty"`
	LastResult    LastResult           `json:"last_result"`
	NextCheck     time.Time            `json:"next_check,omitempty"`
	Entries       map[string]Entry     `json:"entries"`
	Ignored       map[string][]Ignored `json:"ignored"`
}

type declinedV1 struct {
	TrackID string    `json:"track_id"`
	Until   time.Time `json:"until"`
}

type journalDocV1 struct {
	Version       int                   `json:"version"`
	AccountUID    int64                 `json:"account_uid,omitempty"`
	HasPlus       bool                  `json:"has_plus,omitempty"`
	LastAttempt   time.Time             `json:"last_attempt,omitempty"`
	LastCompleted time.Time             `json:"last_completed,omitempty"`
	LastResult    LastResult            `json:"last_result"`
	NextCheck     time.Time             `json:"next_check,omitempty"`
	Entries       map[string]Entry      `json:"entries"`
	Declined      map[string]declinedV1 `json:"declined"`
}

type declinedV2 struct {
	TrackID       string    `json:"track_id"`
	LocalLabel    string    `json:"local_label,omitempty"`
	MatchedArtist string    `json:"matched_artist,omitempty"`
	MatchedTitle  string    `json:"matched_title,omitempty"`
	MatchedAlbum  string    `json:"matched_album,omitempty"`
	MatchedYear   string    `json:"matched_year,omitempty"`
	Confidence    int       `json:"confidence,omitempty"`
	Exact         bool      `json:"exact,omitempty"`
	Codec         string    `json:"codec,omitempty"`
	DeclinedAt    time.Time `json:"declined_at,omitempty"`
}

type journalDocV2 struct {
	Version       int                     `json:"version"`
	AccountUID    int64                   `json:"account_uid,omitempty"`
	HasPlus       bool                    `json:"has_plus,omitempty"`
	LastAttempt   time.Time               `json:"last_attempt,omitempty"`
	LastCompleted time.Time               `json:"last_completed,omitempty"`
	LastResult    LastResult              `json:"last_result"`
	NextCheck     time.Time               `json:"next_check,omitempty"`
	Entries       map[string]Entry        `json:"entries"`
	Declined      map[string][]declinedV2 `json:"declined"`
}

// Journal is a thread-safe, atomically persisted check cache.
type Journal struct {
	path string
	mu   sync.Mutex
	doc  journalDoc
}

// NewJournal loads a journal from path. Missing, corrupt or old files
// are treated as an empty journal.
func NewJournal(path string) *Journal {
	j := &Journal{path: path, doc: emptyDoc()}
	j.load()
	return j
}

func emptyDoc() journalDoc {
	return journalDoc{
		Version: journalVersion,
		Entries: map[string]Entry{},
		Ignored: map[string][]Ignored{},
	}
}

func (j *Journal) load() {
	if j.path == "" {
		return
	}
	raw, err := os.ReadFile(j.path)
	if err != nil {
		return
	}
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return
	}
	switch head.Version {
	case journalVersion:
		var doc journalDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			return
		}
		j.doc = normalizeDoc(doc)
	case 2:
		var old journalDocV2
		if err := json.Unmarshal(raw, &old); err != nil {
			return
		}
		j.doc = migrateV2(old)
		// Persist the migration right away so a crash before the first
		// check does not repeat it (and does not lose the migrated list).
		j.Save()
	case 1:
		var old journalDocV1
		if err := json.Unmarshal(raw, &old); err != nil {
			return
		}
		j.doc = migrateV1(old)
		// Persist the migration right away so a crash before the first
		// check does not repeat it (and does not lose the migrated list).
		j.Save()
	}
}

func normalizeDoc(doc journalDoc) journalDoc {
	doc.Version = journalVersion
	if doc.Entries == nil {
		doc.Entries = map[string]Entry{}
	}
	if doc.Ignored == nil {
		doc.Ignored = map[string][]Ignored{}
	}
	return doc
}

// migrateV2 converts the v2 declined list into the v3 ignored list.
// Rejections keep working by track ID (duration stays empty).
func migrateV2(old journalDocV2) journalDoc {
	doc := journalDoc{
		Version:       journalVersion,
		AccountUID:    old.AccountUID,
		HasPlus:       old.HasPlus,
		LastAttempt:   old.LastAttempt,
		LastCompleted: old.LastCompleted,
		LastResult:    old.LastResult,
		NextCheck:     old.NextCheck,
		Entries:       old.Entries,
		Ignored:       map[string][]Ignored{},
	}
	if doc.Entries == nil {
		doc.Entries = map[string]Entry{}
	}
	for path, list := range old.Declined {
		for _, d := range list {
			if d.TrackID == "" {
				continue
			}
			doc.Ignored[path] = append(doc.Ignored[path], Ignored{
				TrackID:       d.TrackID,
				LocalLabel:    d.LocalLabel,
				MatchedArtist: d.MatchedArtist,
				MatchedTitle:  d.MatchedTitle,
				MatchedAlbum:  d.MatchedAlbum,
				MatchedYear:   d.MatchedYear,
				Confidence:    d.Confidence,
				Exact:         d.Exact,
				Codec:         d.Codec,
				IgnoredAt:     d.DeclinedAt,
			})
		}
	}
	return doc
}

// migrateV1 converts the one-rejection-per-path journal into the v3 list.
// Expired rejections are dropped: v1 treated them as forgotten. Metadata
// is copied from the matching "file:" entry when it is still present.
func migrateV1(old journalDocV1) journalDoc {
	now := time.Now()
	doc := journalDoc{
		Version:       journalVersion,
		AccountUID:    old.AccountUID,
		HasPlus:       old.HasPlus,
		LastAttempt:   old.LastAttempt,
		LastCompleted: old.LastCompleted,
		LastResult:    old.LastResult,
		NextCheck:     old.NextCheck,
		Entries:       old.Entries,
		Ignored:       map[string][]Ignored{},
	}
	if doc.Entries == nil {
		doc.Entries = map[string]Entry{}
	}
	for path, d := range old.Declined {
		if d.TrackID == "" {
			continue
		}
		if !d.Until.IsZero() && !now.Before(d.Until) {
			continue
		}
		rec := Ignored{
			TrackID:    d.TrackID,
			LocalLabel: filepath.Base(path),
			IgnoredAt:  now,
		}
		if !d.Until.IsZero() {
			rec.IgnoredAt = d.Until.Add(-DeclinedTTL)
		}
		if e, ok := doc.Entries["file:"+path]; ok {
			rec.MatchedArtist = e.MatchedArtist
			rec.MatchedTitle = e.MatchedTitle
			rec.MatchedAlbum = e.MatchedAlbum
			rec.MatchedYear = e.MatchedYear
			rec.Confidence = e.Confidence
			rec.Exact = e.Exact
			rec.Codec = e.Codec
			rec.DurationMs = e.MatchedDurationMs
		}
		doc.Ignored[path] = append(doc.Ignored[path], rec)
	}
	return doc
}

// Save writes the journal atomically (temp → rename).
func (j *Journal) Save() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.saveLocked()
}

func (j *Journal) saveLocked() {
	if j.path == "" {
		return
	}
	raw, err := json.Marshal(j.doc)
	if err != nil {
		return
	}
	tmp := j.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, j.path); err != nil {
		_ = os.Remove(tmp)
	}
}

// SetAccount updates the cached account. A changed uid clears everything;
// a Plus transition false→true clears the "no lossless" results so the
// collection is checked again. It reports whether a reset happened.
func (j *Journal) SetAccount(uid int64, hasPlus bool) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	reset := false
	switch {
	case j.doc.AccountUID != 0 && j.doc.AccountUID != uid:
		j.doc = emptyDoc()
		reset = true
	case hasPlus && !j.doc.HasPlus && j.doc.AccountUID != 0:
		j.doc.Entries = map[string]Entry{}
		j.doc.NextCheck = time.Time{}
		reset = true
	}
	j.doc.AccountUID = uid
	j.doc.HasPlus = hasPlus
	return reset
}

// Get returns one entry.
func (j *Journal) Get(key string) (Entry, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.doc.Entries[key]
	return e, ok
}

// Put stores one entry.
func (j *Journal) Put(key string, e Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.doc.Entries == nil {
		j.doc.Entries = map[string]Entry{}
	}
	j.doc.Entries[key] = e
}

// Due reports whether the entry is missing or its next check has arrived.
func (j *Journal) Due(key string, now time.Time) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.doc.Entries[key]
	if !ok || e.NextCheck.IsZero() {
		return true
	}
	return !now.Before(e.NextCheck)
}

// Begin marks the start of a check attempt.
func (j *Journal) Begin(now time.Time) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.doc.LastAttempt = now
}

// Finish records the completed check. A successful check (even with zero
// findings) schedules the next auto-check in 7 days; an error retries in
// 24 hours and does not overwrite LastCompleted.
func (j *Journal) Finish(now time.Time, found int, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.doc.LastAttempt = now
	j.doc.LastResult = LastResult{Found: found}
	if err != nil {
		j.doc.LastResult.Error = err.Error()
		j.doc.NextCheck = now.Add(RetryAfterError)
		return
	}
	j.doc.LastCompleted = now
	j.doc.NextCheck = now.Add(AutoCheckInterval)
}

// DueCheck reports whether the whole collection check is due.
func (j *Journal) DueCheck(now time.Time) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.doc.NextCheck.IsZero() || !now.Before(j.doc.NextCheck)
}

// Status returns a copy for the UI.
func (j *Journal) Status() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	return Status{
		LastAttempt:   j.doc.LastAttempt,
		LastCompleted: j.doc.LastCompleted,
		Found:         j.doc.LastResult.Found,
		Error:         j.doc.LastResult.Error,
		NextCheck:     j.doc.NextCheck,
	}
}

// Ignore remembers an ignored search match for a local file. Ignoring
// the same candidate again replaces its metadata; another candidate is
// appended.
func (j *Journal) Ignore(path string, d Ignored) {
	if path == "" || d.TrackID == "" {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.doc.Ignored == nil {
		j.doc.Ignored = map[string][]Ignored{}
	}
	if d.IgnoredAt.IsZero() {
		d.IgnoredAt = time.Now()
	}
	list := j.doc.Ignored[path]
	for i := range list {
		if list[i].TrackID == d.TrackID {
			list[i] = d
			j.doc.Ignored[path] = list
			return
		}
	}
	j.doc.Ignored[path] = append(list, d)
}

// IsIgnored reports whether this local file + candidate is ignored. The
// candidate matches by track ID while its duration agrees with the stored
// fingerprint; a legacy record without a duration matches by ID alone.
func (j *Journal) IsIgnored(path, trackID string, durationMs int64) bool {
	if path == "" || trackID == "" {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, d := range j.doc.Ignored[path] {
		if d.TrackID != trackID {
			continue
		}
		if DurationMismatch(d.DurationMs, durationMs) {
			continue
		}
		return true
	}
	return false
}

// Unignore removes one ignore and returns its stored metadata.
func (j *Journal) Unignore(path, trackID string) (Ignored, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	list := j.doc.Ignored[path]
	for i, d := range list {
		if d.TrackID != trackID {
			continue
		}
		if len(list) == 1 {
			delete(j.doc.Ignored, path)
		} else {
			j.doc.Ignored[path] = append(list[:i], list[i+1:]...)
		}
		return d, true
	}
	return Ignored{}, false
}

// IgnoredList returns every ignored match sorted by newest first.
func (j *Journal) IgnoredList() []IgnoredItem {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]IgnoredItem, 0)
	for path, list := range j.doc.Ignored {
		for _, d := range list {
			label := d.LocalLabel
			if label == "" {
				label = filepath.Base(path)
			}
			out = append(out, IgnoredItem{
				Path: path, FileName: filepath.Base(path), LocalLabel: label,
				TrackID: d.TrackID, MatchedArtist: d.MatchedArtist,
				MatchedTitle: d.MatchedTitle, Album: d.MatchedAlbum,
				Year: d.MatchedYear, Confidence: d.Confidence,
				DurationMs: d.DurationMs,
				IgnoredAt:  d.IgnoredAt, IgnoredAtText: ignoredAtText(d.IgnoredAt),
			})
		}
	}
	sort.Slice(out, func(i, k int) bool {
		if !out[i].IgnoredAt.Equal(out[k].IgnoredAt) {
			return out[i].IgnoredAt.After(out[k].IgnoredAt)
		}
		if out[i].Path != out[k].Path {
			return out[i].Path < out[k].Path
		}
		return out[i].TrackID < out[k].TrackID
	})
	return out
}

func ignoredAtText(t time.Time) string {
	if t.IsZero() {
		return "дата неизвестна"
	}
	return t.Format("02.01.2006 15:04")
}

// Forget drops one check entry, e.g. "file:"+path after an ignore.
func (j *Journal) Forget(key string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.doc.Entries, key)
}

// Prune drops entries for tracks/files that are no longer in the index.
// existingKeys contains track IDs and "file:"+path keys; existingPaths
// contains local paths used by Ignored.
func (j *Journal) Prune(existingKeys, existingPaths map[string]bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for k := range j.doc.Entries {
		if !existingKeys[k] {
			delete(j.doc.Entries, k)
		}
	}
	for p := range j.doc.Ignored {
		if !existingPaths[p] {
			delete(j.doc.Ignored, p)
		}
	}
}

// Path returns the backing file path (tests/observability).
func (j *Journal) Path() string {
	if j.path == "" {
		return ""
	}
	return filepath.Clean(j.path)
}

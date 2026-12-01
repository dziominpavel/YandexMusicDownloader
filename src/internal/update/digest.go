package update

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrNoDigest means the release asset has no sha256 checksum to verify.
var ErrNoDigest = errors.New("в релизе нет контрольной суммы")

// ErrDigestMismatch means the downloaded archive does not match the release.
var ErrDigestMismatch = errors.New("архив повреждён: контрольная сумма не совпала")

// ParseDigest reads the GitHub asset digest ("sha256:<hex>") and returns the
// lowercase hex. A missing digest or a different algorithm yields ErrNoDigest.
func ParseDigest(raw string) (string, error) {
	algo, sum, ok := strings.Cut(strings.TrimSpace(raw), ":")
	if !ok || !strings.EqualFold(algo, "sha256") {
		return "", ErrNoDigest
	}
	sum = strings.ToLower(strings.TrimSpace(sum))
	decoded, err := hex.DecodeString(sum)
	if err != nil || len(decoded) != sha256.Size {
		return "", ErrNoDigest
	}
	return sum, nil
}

// VerifyDigest compares the checksum of the downloaded archive with the one the
// release promised. An empty expectation never passes silently: without it the
// archive is unverifiable and the update must not proceed.
func VerifyDigest(want, got string) error {
	if strings.TrimSpace(want) == "" {
		return ErrNoDigest
	}
	if !strings.EqualFold(strings.TrimSpace(want), strings.TrimSpace(got)) {
		return ErrDigestMismatch
	}
	return nil
}

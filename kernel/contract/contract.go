// Package contract implements Ring-0 pure, zero-I/O truth-boundary contracts:
// recovery seeds, proof-gate entries, evidence claims, and advisory-only
// retention records. Other kernel commands may reuse it; at the time of
// writing only cmd/xyz-hyper calls it.
package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MaxBytes bounds any single contract payload to 1 MiB to fail closed against
// oversized or DoS inputs.
const MaxBytes = 1 << 20

// IsLowerHex64 reports whether s is a lowercase 64-character hexadecimal string.
func IsLowerHex64(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func decodeStrictJSON(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing JSON data")
	}
	return nil
}

// ParseRetentionRecords strictly decodes a JSON array of RetentionRecord for
// planners such as "xyz-hyper contract retention". It applies the same rules
// as ValidateBytes: at most MaxBytes, no unknown fields (a misspelled "pinned"
// must not be silently dropped), no trailing data, and a JSON array rather
// than null. It does not validate the records themselves; EvaluateRetention does.
func ParseRetentionRecords(raw []byte) ([]RetentionRecord, error) {
	if len(raw) > MaxBytes {
		return nil, errors.New("retention records exceed 1 MiB limit")
	}
	var recs []RetentionRecord
	if err := decodeStrictJSON(raw, &recs); err != nil {
		return nil, err
	}
	if recs == nil {
		return nil, errors.New("retention records must be a JSON array")
	}
	return recs, nil
}

// ValidateBytes validates a bounded JSON contract payload (seed, proof, claim, or retention)
// with strict field decoding and returns its lowercase SHA-256 hex receipt.
// It only validates; it never writes, deletes, or executes anything.
func ValidateBytes(kind string, raw []byte) (string, error) {
	if len(raw) > MaxBytes {
		return "", errors.New("contract payload exceeds 1 MiB limit")
	}
	switch kind {
	case "seed":
		var s XYZSeedV1
		if err := decodeStrictJSON(raw, &s); err != nil {
			return "", err
		}
		if err := s.Validate(); err != nil {
			return "", err
		}
	case "proof":
		var e ProofGateEntry
		if err := decodeStrictJSON(raw, &e); err != nil {
			return "", err
		}
		if err := e.ValidatePromotion(); err != nil {
			return "", err
		}
	case "claim":
		var c EvidenceClaim
		if err := decodeStrictJSON(raw, &c); err != nil {
			return "", err
		}
		if err := c.Validate(); err != nil {
			return "", err
		}
	case "retention":
		var r RetentionRecord
		if err := decodeStrictJSON(raw, &r); err != nil {
			return "", err
		}
		if err := r.Validate(); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("unknown contract kind %q (expected seed, proof, claim, or retention)", kind)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

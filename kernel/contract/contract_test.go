package contract

import (
	"strings"
	"testing"
)

func TestValidateBytesBoundsAndStrictness(t *testing.T) {
	validSeed := `{"schema_version":"xyz-seed-v1","identity":"k","truth_boundary":"tb","next_bounded_action":"act","unload_rule":"u","current_entropy_state_flags":{"termination_reason":"ok","risk_state":"low","context_reset_required":false,"external_claim_status":"candidate_only"},"failure_breadcrumbs":["b"],"local_environment_pointers":{"cwd":".","seed_ref":"s","proof_commands":["go test"],"expected_files":["a.go"]}}`
	validProof := `{"claim":"ok","source":"local","status":"verified","proof_cmd":"go test","exit_code":0,"receipt_sha256":"` + strings.Repeat("c", 64) + `"}`
	validClaim := `{"claim_class":"protocol","statement":"strict decode","status":"verified"}`
	validRetention := `{"id":"r1","tier":"L2_decay","created_at_unix":100,"expires_at_unix":200,"bytes":64,"reason":"ttl handoff"}`

	for _, tc := range []struct{ kind, body string }{
		{"seed", validSeed},
		{"proof", validProof},
		{"claim", validClaim},
		{"retention", validRetention},
	} {
		sum, err := ValidateBytes(tc.kind, []byte(tc.body))
		if err != nil || !IsLowerHex64(sum) {
			t.Fatalf("ValidateBytes(%s) failed: sum=%q err=%v", tc.kind, sum, err)
		}
	}

	badCases := []struct{ kind, body string }{
		{"seed", strings.Repeat(" ", MaxBytes+1)},
		{"seed", `{"schema_version":"xyz-seed-v1","unknown":1}`},
		{"seed", validSeed + ` {}`},
		{"seed", `{"schema_version":"xyz-seed-v1"}`},
		{"proof", `{"claim":"c","source":"s","status":"verified","exit_code":1}`},
		{"proof", `not-json`},
		{"claim", `{"claim_class":"metaphor","statement":"x","status":"verified"}`},
		{"claim", `not-json`},
		{"retention", `{"id":"r1","tier":"L2_decay","created_at_unix":100,"reason":"missing ttl"}`},
		{"retention", `{"id":"r1","extra":1}`},
		{"retention", `not-json`},
		{"bogus", `{}`},
	}
	for _, tc := range badCases {
		if _, err := ValidateBytes(tc.kind, []byte(tc.body)); err == nil {
			t.Fatalf("expected error for kind=%q body=%q", tc.kind, tc.body)
		}
	}
	if IsLowerHex64(strings.Repeat("A", 64)) || IsLowerHex64("abc") || IsLowerHex64(strings.Repeat("g", 64)) {
		t.Fatal("IsLowerHex64 must reject uppercase, short, and non-hex input")
	}
}

// FuzzValidateBytes exercises mutated JSON payloads to verify the Ring-0
// contract gate never panics, only accepts known kinds, and always returns a
// lowercase 64-char SHA-256 hex receipt whenever validation succeeds.
func FuzzValidateBytes(f *testing.F) {
	known := map[string]bool{"seed": true, "proof": true, "claim": true, "retention": true}
	f.Add("seed", []byte(`{"schema_version":"xyz-seed-v1"}`))
	f.Add("proof", []byte(`{"claim":"x","source":"y","status":"verified","proof_cmd":"z","exit_code":0,"receipt_sha256":"`+strings.Repeat("a", 64)+`"}`))
	f.Add("claim", []byte(`{"claim_class":"metaphor","statement":"m","status":"verified"}`))
	f.Add("claim", []byte(`{"claim_class":"fact","statement":"f","status":"candidate"}`))
	f.Add("retention", []byte(`{"id":"r1","tier":"L1_active","created_at_unix":100,"bytes":1,"reason":"seed"}`))
	f.Fuzz(func(t *testing.T, kind string, raw []byte) {
		sum, err := ValidateBytes(kind, raw)
		if err == nil {
			if !IsLowerHex64(sum) {
				t.Fatalf("ValidateBytes(%q) returned invalid hex %q", kind, sum)
			}
			if !known[kind] {
				t.Fatalf("ValidateBytes accepted unknown kind %q", kind)
			}
		}
	})
}

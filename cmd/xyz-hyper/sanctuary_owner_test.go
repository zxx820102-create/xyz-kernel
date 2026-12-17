package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Test the actual JS in the two views with a mock DOM, then submit its request
// to a real handler after restart. No listener or external browser is needed.
func TestSanctuaryOwnerContinuity(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("XYZ_FAMILY_REQUIRED") == "1" {
			t.Fatal(err)
		}
		t.Skip("JS handoff check needs node; use scripts/family_handoff.sh to require it")
	}
	dir := t.TempDir()
	now := time.Now()
	h := selfApp(t, dir, &now)
	wish, owner := localWish(t, h)
	localPost(t, h, "/api/offer", "", map[string]string{"wish_id": wish.ID, "message": "here"}, 200)
	offer := warmState(t, h)["wishes"].([]any)[0]
	input, err := json.Marshal(map[string]any{
		"quiet": warmRequest(t, h, http.MethodGet, "/sanctuary", "", 200),
		"full":  warmRequest(t, h, http.MethodGet, "/", "", 200),
		"offer": offer, "wish": wish, "owner": owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "../../scripts/sanctuary_owner.cjs")
	cmd.Stdin = bytes.NewReader(input)
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("JS handoff: %v", err)
	}
	var sent struct {
		Owner string
		Body  map[string]any
	}
	if json.Unmarshal(raw, &sent) != nil || sent.Owner != owner || sent.Body["wish_id"] != wish.ID {
		t.Fatal("sanctuary did not transfer ownership to the full app")
	}
	h = selfApp(t, dir, &now)
	localPost(t, h, "/api/confirm", "", sent.Body, 403)
	localPost(t, h, "/api/confirm", sent.Owner, sent.Body, 200)
	if warmState(t, h)["confirmed_helps"] != float64(0) {
		t.Fatal("same-node test must not mint real credit")
	}
	t.Log("Embedded JS in mocked DOM saved and reused the real receipt; disabled storage warned. In-process handler rejected missing credential and accepted original after restart. Same-node credit stayed zero.")
}

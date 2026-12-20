package main

import (
	"strings"
	"testing"
)

// PIT-Z1220-13: every forget outcome says in words what happened.
func TestForgetCLIExplainsOutcome(t *testing.T) {
	f := newForgetFixture(t)
	id := f.rows[1]["id"]
	base := []string{"forget", id, "--key", f.keyPath, "--dir", f.dir}
	out, err := runOut(t, base...)
	if err == nil || !strings.Contains(err.Error(), "还没删") || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("preview must fail with a not-deleted-yet hint, got %v", err)
	}
	if !strings.Contains(out, id) || !strings.Contains(out, forgetWarning) || strings.Contains(out, f.rows[1]["text"]) {
		t.Fatalf("preview output %q", out)
	}
	f.checkViews(t, true)
	if out, err = runOut(t, append(base, "--yes")...); err != nil || !strings.HasPrefix(out, "已删除 1 条记忆。") || !strings.Contains(out, "forget-receipts.xyze") {
		t.Fatalf("--yes: %v %q", err, out)
	}
	f.checkViews(t, false)
	if out, err = runOut(t, append(base, "--yes")...); err != nil || !strings.Contains(out, "删除了 0 条") {
		t.Fatalf("repeat --yes: %v %q", err, out)
	}
	if out, err = runOut(t, base...); err != nil || !strings.Contains(out, "什么都没删") {
		t.Fatalf("preview of an absent ID: %v %q", err, out)
	}
	if out, err = runOut(t, "forget", id, "--verify-receipt", "--key", f.keyPath, "--dir", f.dir); err != nil || !strings.Contains(out, "找到这条 ID 的删除回执") {
		t.Fatalf("--verify-receipt: %v %q", err, out)
	}
	other := []string{"forget", f.rows[0]["id"], "--key", f.keyPath, "--dir", f.dir}
	if out, err = runOut(t, append(other, "--verify-receipt")...); err != nil || !strings.Contains(out, "没有找到这条 ID 的删除回执") {
		t.Fatalf("--verify-receipt absent: %v %q", err, out)
	}
	if out, err = runOut(t, append(other, "--yes", "--no-receipt")...); err != nil || !strings.Contains(out, "已删除 1 条记忆") || !strings.Contains(out, "没有留删除回执") {
		t.Fatalf("--no-receipt: %v %q", err, out)
	}
}

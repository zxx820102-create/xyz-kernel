package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestForgetNoReceipt(t *testing.T) {
	for _, via := range []string{"CLI", "Studio"} {
		t.Run(via, func(t *testing.T) {
			f := newForgetFixture(t)
			before := forgetFiles(t, f.dir)
			id := f.rows[1]["id"]
			body := `{"id":"` + id + `","confirm":true,"no_receipt":true}`
			switch via {
			case "CLI":
				f.cli(t, "--no-receipt")
				if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
					t.Fatal("preview wrote files")
				}
				if f.cli(t, "--yes", "--no-receipt") != forgetResultText(1, false) {
					t.Fatal("CLI did not forget")
				}
			case "Studio":
				r := httptest.NewRequest("POST", "http://127.0.0.1/api/forget", strings.NewReader(body))
				r.Header.Set("X-XYZ-Memory-Token", "test-token")
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				newStudioHandler(f.dir, f.key, "test-token").ServeHTTP(w, r)
				if w.Code != 200 || !strings.Contains(w.Body.String(), `"forgotten":1`) {
					t.Fatalf("Studio result: %d", w.Code)
				}
				if !strings.Contains(studioHTML, "不留回执") || !strings.Contains(studioHTML, "no_receipt: noReceipt") {
					t.Fatal("missing Studio option")
				}
			}
			after := forgetFiles(t, f.dir)
			if len(after) != 1 || reflect.DeepEqual(before, after) {
				t.Fatal("expected only a rewritten volume")
			}
			if f.cli(t, "--verify-receipt") != receiptResultText(false) || f.cli(t, "--yes") != forgetResultText(0, true) || !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
				t.Fatal("receipt created after opt-out")
			}
			f.checkViews(t, false)
		})
	}
}

func TestForgetNoReceiptPreservesHistory(t *testing.T) {
	f := newForgetFixture(t)
	f.cli(t, "--yes")
	before := forgetFiles(t, f.dir)
	f.rows = []record{nil, f.rows[0]}
	if f.cli(t, "--no-receipt", "--yes") != forgetResultText(1, false) || f.cli(t, "--verify-receipt") != receiptResultText(false) {
		t.Fatal("unwanted receipt")
	}
	after := forgetFiles(t, f.dir)
	path := filepath.Join(f.dir, forgetReceiptFile)
	if len(after) != len(before) || !reflect.DeepEqual(before[path], after[path]) {
		t.Fatal("changed prior history")
	}
	id := f.rows[1]["id"]
	for _, args := range [][]string{{"forget", id, "--no-receipt", "--verify-receipt"}, {"forget", id, "--no-receipt", "--no-receipt"}} {
		if _, err := parse(args); err == nil {
			t.Fatal("accepted ambiguous options")
		}
	}
}

func TestForgetNoReceiptAfterInterruption(t *testing.T) {
	f := newForgetFixture(t)
	f.extraVolume(t, "z", f.rows[1])
	stage := filepath.Join(f.dir, ".xyz-forget")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	paths, err := stageForget(f.dir, stage, f.key, f.rows[1]["id"])
	if err != nil || len(paths) != 2 {
		t.Fatal("could not stage duplicate")
	}
	moves, err := prepareForgetPlan(stage, f.key, paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := publishForgetMove(f.dir, stage, moves[0]); err != nil {
		t.Fatal(err)
	}
	f.cli(t, "--yes", "--no-receipt")
	f.checkViews(t, false)
	if len(forgetFiles(t, f.dir)) != 1 || f.cli(t, "--verify-receipt") != receiptResultText(false) {
		t.Fatal("resuming opt-out created a receipt")
	}
	for _, bad := range []string{"null", "0", `"true"`, `false,"no_receipt":true`} {
		raw := []byte(`{"confirm":true,"id":"` + f.rows[0]["id"] + `","no_receipt":` + bad + `}`)
		if _, _, ok := confirmedForgetID(raw); ok {
			t.Fatalf("accepted no_receipt value %s", bad)
		}
	}
}

// --no-receipt stays traceless, so it cannot list the volume it rewrote. The
// confirmation must say what that costs, and only when the person chose it.
func TestForgetNoReceiptSaysWhatItCannotCover(t *testing.T) {
	f := newForgetFixture(t)
	const zh, en = "也可能读出来", "may be read back"
	if out := f.cli(t); strings.Contains(out, zh) || strings.Contains(out, en) {
		t.Fatalf("plain preview carries the opt-out note: %q", out)
	}
	for name, out := range map[string]string{"preview": f.cli(t, "--no-receipt"), "result": f.cli(t, "--yes", "--no-receipt")} {
		if !strings.Contains(out, zh) || !strings.Contains(out, en) {
			t.Fatalf("%s lacks the note: %q", name, out)
		}
		for _, bad := range []string{"绝对", "永不", "百分之百", "absolutely", "never again", "100%"} {
			if strings.Contains(out, bad) {
				t.Fatalf("%s overpromises with %q", name, bad)
			}
		}
	}
	if strings.Count(studioScript, zh) != 1 || strings.Count(studioScript, en) != 1 || !strings.Contains(studioScript, "noReceipt ? T().noReceiptNote") {
		t.Fatal("Studio confirmation lacks the note")
	}
}

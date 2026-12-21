package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// 旧版导入留下的记录：只有六个固定键、没有时间。
func stripOptional(rows []record) []record {
	out := make([]record, len(rows))
	for i, r := range rows {
		c := record{}
		for _, k := range []string{"id", "source", "source_sha256", "role", "text", "visibility"} {
			c[k] = r[k]
		}
		out[i] = c
	}
	return out
}

func studioImport(t *testing.T, h http.Handler, ck *http.Cookie, body string) (int, map[string]int, string) {
	t.Helper()
	req := studioTestRequest(http.MethodPost, "/api/import", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(ck)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var j map[string]int
	_ = json.Unmarshal(rec.Body.Bytes(), &j)
	return rec.Code, j, rec.Body.String()
}

func studioLogin(t *testing.T, h http.Handler, tok string) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, studioTestRequest(http.MethodGet, "/?token="+tok, nil))
	if len(rec.Result().Cookies()) == 0 {
		t.Fatalf("no cookie: %d", rec.Code)
	}
	return rec.Result().Cookies()[0]
}

// 老用户已经入库的旧记录（无时间）：重导同一个文件，要补上时间，不能重复入库，也不能报冲突。
func TestReimportBackfillsTimeWithoutDuplicates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{7}
	rows, err := parseDirectInput("text", "conversations.json", chatgptFixture(t))
	if err != nil || len(rows) != 3 {
		t.Fatalf("parse: %d %v", len(rows), err)
	}
	if added, _, _, err := ingestRecordsToDir(dir, key, stripOptional(rows), maxRecords); err != nil || added != 3 {
		t.Fatalf("old-style import: %d %v", added, err)
	}
	h := newStudioHandler(dir, key, "tok-backfill-1234567890")
	ck := studioLogin(t, h, "tok-backfill-1234567890")
	body, _ := json.Marshal(map[string]string{"source": "text", "filename": "conversations.json", "content": string(chatgptFixture(t))})
	code, j, raw := studioImport(t, h, ck, string(body))
	if code != 200 || j["added"] != 0 || j["enriched"] != 3 {
		t.Fatalf("reimport: %d %s (want added=0 enriched=3)", code, raw)
	}
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil || len(byID) != 3 {
		t.Fatalf("vault after backfill: n=%d err=%v", len(byID), err)
	}
	for _, r := range rows {
		if byID[r["id"]]["time"] != r["time"] || byID[r["id"]]["conv"] != r["conv"] {
			t.Fatalf("record %s did not get its time/conv: %v", r["id"][:8], byID[r["id"]])
		}
	}
	// 再导一次：什么都不新增，也不再重复补。
	code, j, raw = studioImport(t, h, ck, string(body))
	if code != 200 || j["added"] != 0 || j["enriched"] != 0 || j["skipped_dup"] != 3 {
		t.Fatalf("third import: %d %s", code, raw)
	}
	vols, _ := listVaultVolumes(dir)
	if len(vols) != 2 {
		t.Fatalf("want exactly the old volume plus one backfill volume, got %d", len(vols))
	}
}

// 核心六键对不上仍然是冲突（失败关闭）；补时间只在六键全等时才算。
func TestBackfillStillRefusesDifferentCore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{8}
	a := makeRecord("chatgpt", zeroSHA, "cg:0:n", "user", "原文")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{a}, 10); err != nil {
		t.Fatal(err)
	}
	b := makeRecord("chatgpt", zeroSHA, "cg:0:n", "user", "原文")
	b["text"], b["time"] = "被改过的原文", "2026-06-15T08:30:00Z"
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{b}, 10); err != errDirConflict {
		t.Fatalf("want errDirConflict, got %v", err)
	}
	// 已有时间的记录，被另一个不同时间冲掉也不行。
	c := makeRecord("chatgpt", zeroSHA, "cg:0:m", "user", "另一句")
	c["time"] = "2026-06-15T08:30:00Z"
	d := makeRecord("chatgpt", zeroSHA, "cg:0:m", "user", "另一句")
	d["time"] = "2026-06-16T08:30:00Z"
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{c}, 10); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{d}, 10); err != errDirConflict {
		t.Fatalf("a different time must conflict, got %v", err)
	}
}

// 补过时间的记录在两个卷里各有一份；忘记它要两份都清掉，库照常能读。
func TestForgetRemovesEnrichedRecordFromBothVolumes(t *testing.T) {
	f := newForgetFixture(t)
	target := f.rows[1]
	rich := record{}
	for k, v := range target {
		rich[k] = v
	}
	rich["time"], rich["conv"] = "2026-06-15T08:30:00Z", "conv-x-1"
	if added, _, _, err := ingestRecordsToDir(f.dir, f.key, []record{rich}, maxRecords); err != nil || added != 0 {
		t.Fatalf("backfill: %d %v", added, err)
	}
	f.cli(t, "--yes")
	byID, _, _, err := loadAllVolumeRecords(f.dir, f.key)
	if err != nil {
		t.Fatalf("vault unreadable after forget: %v", err)
	}
	if _, still := byID[target["id"]]; still || len(byID) != 2 {
		t.Fatalf("forgotten record still readable or others lost: n=%d still=%v", len(byID), still)
	}
}

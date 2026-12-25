package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The file the page hands out, two sheets and the line it shows are enough on a
// new computer; the file alone holds no key and no readable memory.
func TestStudioBackupOpensOnANewComputer(t *testing.T) {
	setTestHome(t)
	keyPath, dir, _, err := prepareStartPaths("")
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{makeRecord("chatgpt", zeroSHA, "a", "user", "国庆想去云南玩一周")}, 100); err != nil {
		t.Fatal(err)
	}
	h := newStudioHandler(dir, key, iconTok)
	rec := iconRequest(h, http.MethodPost, "/api/backup", "{}", nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="xyz-memory-backup-`) {
		t.Fatal(rec.Code, rec.Header())
	}
	if raw := rec.Body.Bytes(); containsKeyMaterial(raw, key) || strings.Contains(rec.Body.String(), "云南") {
		t.Fatal("the backup holds the key or readable memories")
	}
	cmd, err := url.PathUnescape(rec.Header().Get("X-Restore-Command"))
	if want := "xyz-memory suitcase restore --in 'BACKUP_FILE' --s1 'SHEET_A' --s2 'SHEET_B'"; err != nil || cmd != want {
		t.Fatalf("the line is for another computer and may name no path of this one: %q %v", cmd, err)
	}
	if cmd := restoreCommand(filepath.Join(t.TempDir(), "vault")); !strings.Contains(cmd, " --key '") || !strings.Contains(cmd, " --dir '") {
		t.Errorf("a vault kept elsewhere must be spelled out: %q", cmd)
	}
	shares, err := splitKey2Of3(key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "b.zip")
	if err := os.WriteFile(file, rec.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	setTestHome(t) // the new computer: another home, nothing opened yet
	// People copy the whole printed line, label included.
	if err := run([]string{"suitcase", "restore", "--in", file, "--s1", "Share #3: " + shares[2], "--s2", "share-1: " + shares[0]}, strings.NewReader(""), &strings.Builder{}, false, false); err != nil {
		t.Fatal(err)
	}
	newKey, newDir, created, err := prepareStartPaths("") // what start does next
	if err != nil || created || newDir == dir {
		t.Fatalf("start must find the restored key: created %v, %v", created, err)
	}
	got, err := loadKey(newKey)
	if err != nil || got != key {
		t.Fatal("key not back", err)
	}
	if out := mcpSearchText(t, newDir, got, "云南", 10); !strings.Contains(out, "国庆想去云南") {
		t.Fatalf("memory not back:\n%s", out)
	}
	h = newStudioHandler(newDir, key, iconTok)
	for name, edit := range map[string]func(*http.Request){
		"no token":   func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") },
		"other page": func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:9999") },
	} {
		if rec := iconRequest(h, http.MethodPost, "/api/backup", "{}", edit); rec.Code == 200 {
			t.Errorf("%s got the backup", name)
		}
	}
}

// One file of another key, or half a file, must be named: an empty page looks
// like everything is gone.
func TestUnreadableVolumeIsNamed(t *testing.T) {
	dir, key, _ := proposalRoom(t)
	raw, err := encodeRows([]record{makeRecord("text", zeroSHA, "x", "note", "别人的")})
	if err != nil || seal(filepath.Join(dir, "vol-9-other.xyze"), [32]byte{99}, raw) != nil {
		t.Fatal("setup", err)
	}
	rec := iconRequest(newStudioHandler(dir, key, iconTok), http.MethodGet, "/api/search?q=x", "", nil)
	if rec.Code == 200 || !strings.Contains(rec.Body.String(), "vol-9-other.xyze") || !strings.Contains(rec.Body.String(), "另一把钥匙") || !strings.Contains(rec.Body.String(), "别的记忆都还在") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(studioScriptLogic, "note.textContent = await r.text(); // say it") {
		t.Error("the page must show what the server says")
	}
	if err := os.Remove(filepath.Join(dir, "vol-9-other.xyze")); err != nil {
		t.Fatal(err)
	}
	if out := mcpSearchText(t, dir, key, "云南", 10); !strings.Contains(out, "国庆想去云南") {
		t.Fatal("following the advice must bring everything back")
	}
}

// When no file opens, the key is what is wrong; moving files away would not help.
func TestWrongKeyIsSaidPlainly(t *testing.T) {
	dir, _, _ := proposalRoom(t)
	rec := iconRequest(newStudioHandler(dir, [32]byte{99}, iconTok), http.MethodGet, "/api/search?q=x", "", nil)
	if rec.Code == 200 || !strings.Contains(rec.Body.String(), "钥匙打不开这里的任何一份记忆") || strings.Contains(rec.Body.String(), "挪到别处") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

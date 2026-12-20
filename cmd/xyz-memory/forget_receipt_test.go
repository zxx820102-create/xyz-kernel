package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func testReceiptMAC(key [32]byte, purpose, value string) string {
	child := hmac.New(sha256.New, key[:])
	child.Write([]byte("xyz-memory/forget/" + purpose + "/v1"))
	mac := hmac.New(sha256.New, child.Sum(nil))
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestForgetEncryptedReceipt(t *testing.T) {
	f := newForgetFixture(t)
	id := f.rows[1]["id"]
	f.cli(t, "--yes")
	files := forgetFiles(t, f.dir)
	path := filepath.Join(f.dir, "forget-receipts.xyze")
	raw := files[path]
	plain, err := openMemory(path, f.key)
	if err != nil {
		t.Fatalf("cannot open receipt: %v", err)
	}
	var row map[string]string
	want := testReceiptMAC(f.key, "id", id)
	if json.Unmarshal(plain, &row) != nil || len(row) != 2 || row["id_hmac_sha256"] != want || row["time"] == "" {
		t.Fatal("expected only keyed ID tag and time")
	}
	hash := sha256.Sum256([]byte(id))
	for _, v := range []string{id, hex.EncodeToString(hash[:]), want, row["time"], "id_hmac_sha256", f.rows[1]["text"]} {
		if bytes.Contains(raw, []byte(v)) {
			t.Fatal("receipt exposes a correlatable field")
		}
	}
	wrong := f.key
	wrong[0] ^= 1
	if _, err := openMemory(path, wrong); err == nil || want == testReceiptMAC(wrong, "id", id) {
		t.Fatal("wrong key accepted")
	}
	if bytes.Contains(plain, []byte(id)) || bytes.Contains(plain, []byte(hex.EncodeToString(hash[:]))) {
		t.Fatal("unkeyed ID inside receipt")
	}
	if f.cli(t, "--verify-receipt") != receiptResultText(true) {
		t.Fatal("owner could not match receipt")
	}
	other := f
	other.rows = []record{nil, f.rows[0]}
	if other.cli(t, "--verify-receipt") != receiptResultText(false) || !reflect.DeepEqual(files, forgetFiles(t, f.dir)) {
		t.Fatal("verification wrote or returned a false match")
	}
}

func TestForgetLegacyReceipt(t *testing.T) {
	f := newForgetFixture(t)
	legacy := filepath.Join(f.dir, "forget-receipts.jsonl")
	old := makeRecord("text", hash, "previous", "note", "one previous event")
	sum := sha256.Sum256([]byte(old["id"]))
	oldHash := hex.EncodeToString(sum[:])
	data := []byte(`{"id_sha256":"` + oldHash + `","time":"2026-01-01T00:00:00Z"}` + "\n")
	if err := os.WriteFile(legacy, data, 0o600); err != nil {
		t.Fatal(err)
	}
	previous := f
	previous.rows = []record{nil, old}
	before := forgetFiles(t, f.dir)
	if previous.cli(t, "--verify-receipt") != receiptResultText(true) || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("legacy verification must be read-only")
	}
	f.cli(t, "--yes")
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy plaintext retained")
	}
	path := filepath.Join(f.dir, "forget-receipts.xyze")
	b, err := openMemory(path, f.key)
	if err != nil || bytes.Count(b, []byte("\n")) != 2 || bytes.Contains(b, []byte(oldHash)) || !bytes.Contains(b, []byte(testReceiptMAC(f.key, "legacy", oldHash))) || !bytes.Contains(b, []byte("2026-01-01T00:00:00Z")) {
		t.Fatal("failed to migrate old event with a keyed tag and its original time")
	}
	if previous.cli(t, "--verify-receipt") != receiptResultText(true) || f.cli(t, "--verify-receipt") != receiptResultText(true) {
		t.Fatal("old and new formats must both match")
	}
	after := forgetFiles(t, f.dir)
	f.cli(t, "--yes")
	if !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
		t.Fatal("repeated migration changed output")
	}
}

func TestForgetResumeMigration(t *testing.T) {
	for _, steps := range []int{2, 3, 4} {
		t.Run([]string{"volumes-only", "both-formats", "sealed-only"}[steps-2], func(t *testing.T) {
			f := newForgetFixture(t)
			legacy := filepath.Join(f.dir, "forget-receipts.jsonl")
			old := makeRecord("text", hash, "old", "note", "migrated event")
			sum := sha256.Sum256([]byte(old["id"]))
			data := []byte(`{"id_sha256":"` + hex.EncodeToString(sum[:]) + `","time":"2026-01-01T00:00:00Z"}` + "\n")
			if err := os.WriteFile(legacy, data, 0o600); err != nil {
				t.Fatal(err)
			}
			wrong := f.key
			wrong[0] ^= 1
			if ok, err := verifyForgetReceipt(f.dir, wrong, old["id"]); err == nil || ok {
				t.Fatal("unauthenticated key for legacy lookup")
			}
			stage, moves := f.prepared(t)
			if len(moves) != 4 {
				t.Fatal("expected two volumes and two migration steps")
			}
			for _, m := range moves[:steps] {
				if err := publishForgetMove(f.dir, stage, m); err != nil {
					t.Fatal(err)
				}
			}
			f.cli(t, "--yes")
			if f.cli(t, "--verify-receipt") != receiptResultText(true) {
				t.Fatal("new entry lost")
			}
			if ok, err := verifyForgetReceipt(f.dir, f.key, old["id"]); err != nil || !ok {
				t.Fatal("migrated entry lost")
			}
			if _, err := os.Stat(legacy); !os.IsNotExist(err) {
				t.Fatal("legacy file left behind")
			}
			if _, err := os.Stat(stage); !os.IsNotExist(err) {
				t.Fatal("unfinished migration")
			}
			b, err := openMemory(filepath.Join(f.dir, forgetReceiptFile), f.key)
			if err != nil || bytes.Count(b, []byte("\n")) != 2 {
				t.Fatal("wrong receipt count after interruption")
			}
		})
	}
}

func TestForgetInvalidReceiptStopsBeforeWriting(t *testing.T) {
	f := newForgetFixture(t)
	if f.cli(t, "--verify-receipt") != receiptResultText(false) {
		t.Fatal("unexpected match without receipts")
	}
	f.cli(t, "--yes")
	path := filepath.Join(f.dir, forgetReceiptFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	before := forgetFiles(t, f.dir)
	if _, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err == nil || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("damaged receipt must prevent rewriting")
	}
	if _, err := parse([]string{"forget", f.rows[0]["id"], "--verify-receipt", "--yes"}); err == nil {
		t.Fatal("ambiguous request")
	}
}

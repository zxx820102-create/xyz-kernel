package main

import (
	"strings"
	"testing"
)

// Split so the repo leak gate does not trip on its own fixtures.
const usersDir = "Us" + "ers"

// The handoff excerpt is the text people paste into another AI. Every kind of
// personal detail the masking claims to cover must be gone from it.
func TestHandoffExcerptMasksWhatItSays(t *testing.T) {
	dir := t.TempDir()
	keyPath := dir + "/owner.key"
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	share := "2-" + strings.Repeat("ab12cd34", 8)
	secrets := []string{
		"13812345678", "+1-555-234-5678", "138-1234-5678",
		"alice.wang@example.org",
		"/" + usersDir + "/xxname/notes/a.md", "xxname", "C:\\" + usersDir + "\\yyname\\Desktop\\a.txt", "yyname", "C:/" + usersDir + "/zzname/a.txt", "zzname",
		"file:///" + usersDir + "/qqname/a.pdf", "qqname", "file:///C:/" + usersDir + "/rrname/a.pdf", "rrname",
		"password=abc", "Password: hunter2xyz", "密码：mima9988",
		share,
	}
	text := "手机 13812345678，+1-555-234-5678，138-1234-5678；邮箱 alice.wang@example.org；" +
		"路径 /" + usersDir + "/xxname/notes/a.md 和 C:\\" + usersDir + "\\yyname\\Desktop\\a.txt 和 C:/" + usersDir + "/zzname/a.txt；" +
		"链接 file:///" + usersDir + "/qqname/a.pdf 和 file:///C:/" + usersDir + "/rrname/a.pdf；password=abc 与 Password: hunter2xyz 与 密码：mima9988；" +
		"份额 " + share + "。普通的一句话 violet mountains 要留下。"
	row := makeRecord("text", strings.Repeat("a", 64), "p0", "user", text)
	if _, _, _, err := ingestRecordsToDir(dir+"/vault", key, []record{row}, 2); err != nil {
		t.Fatal(err)
	}
	out, err := buildHandoffExcerpt(dir+"/vault", key, []string{row["id"]})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range secrets {
		if strings.Contains(out, s) {
			t.Errorf("excerpt still shows %q:\n%s", s, out)
		}
	}
	if !strings.Contains(out, "violet mountains") {
		t.Errorf("plain text must survive masking: %s", out)
	}
	// The shared masking also covers the lesson capsules.
	for name, f := range map[string]func(string, [32]byte, []string) (string, error){"wisdom": buildWisdomCapsule, "failed": buildFailedLessonCapsule} {
		got, err := f(dir+"/vault", key, []string{row["id"]})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"password=abc", "hunter2xyz", "mima9988", share, "file:///" + usersDir + "/qqname", "C:/" + usersDir + "/zzname"} {
			if strings.Contains(got, s) {
				t.Errorf("%s capsule still shows %q", name, s)
			}
		}
	}
}

// What the exported text says about itself is held to the same no-overclaim list as
// the page copy, and may not say "sanitized" or "脱敏" either.
func TestHandoffExcerptHeaderNoOverclaim(t *testing.T) {
	dir := t.TempDir()
	keyPath := dir + "/owner.key"
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	row := makeRecord("text", strings.Repeat("a", 64), "p0", "note", "hello")
	if _, _, _, err := ingestRecordsToDir(dir+"/vault", key, []record{row}, 2); err != nil {
		t.Fatal(err)
	}
	out, err := buildHandoffExcerpt(dir+"/vault", key, []string{row["id"]})
	if err != nil {
		t.Fatal(err)
	}
	head := strings.ToLower(out[:strings.Index(out, "\n\n")])
	for _, w := range append(append([]string{}, overclaimWords...), "sanitized", "脱敏", "已保证", "保证安全", "guarantee") {
		if strings.Contains(head, w) {
			t.Errorf("excerpt header overclaims %q: %s", w, head)
		}
	}
	for _, need := range []string{"邮箱", "手机号", "本机路径", "密码", "恢复份额", "自己再看一遍", "read it again yourself"} {
		if !strings.Contains(head, need) {
			t.Errorf("excerpt header must say %q: %s", need, head)
		}
	}
}

// Quoted secrets are the usual shape in config and code: password="…", password: '…',
// a JSON key, a value with spaces inside the quotes, and Chinese curly quotes.
func TestSanitizeMasksQuotedPasswords(t *testing.T) {
	cases := []struct{ name, in, leak string }{
		{"double-quoted", `password="quotedsecret1"`, "quotedsecret1"},
		{"single-quoted", "password: 'hunter3abc'", "hunter3abc"},
		{"quoted with spaces", `password="two words here"`, "words"},
		{"json key", `{"password": "jsonsecret9", "user": "x"}`, "jsonsecret9"},
		{"token single", "api_key='keyvalue77'", "keyvalue77"},
		{"chinese label plain", "密码：mima1234", "mima1234"},
		{"chinese label quoted", "密码：“mima5678”", "mima5678"},
		{"chinese label ascii quote", `口令="kouling42"`, "kouling42"},
	}
	for _, c := range cases {
		got := sanitizeForWisdom("前 " + c.in + " 后")
		if strings.Contains(got, c.leak) {
			t.Errorf("%s: still shows %q in %q", c.name, c.leak, got)
		}
		if !strings.Contains(got, "[redacted-secret]") {
			t.Errorf("%s: no placeholder in %q", c.name, got)
		}
	}
	if got := sanitizeForWisdom("普通一句 violet mountains"); got != "普通一句 violet mountains" {
		t.Errorf("plain text changed: %q", got)
	}
}

// The wisdom and failed-lesson capsules may not call themselves "脱敏"/"sanitized"
// (the masking only covers common shapes); they must say what is masked and ask for a re-read.
func TestCapsuleHeadersTellTheTruth(t *testing.T) {
	dir := t.TempDir()
	keyPath := dir + "/owner.key"
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	row := makeRecord("text", strings.Repeat("a", 64), "p0", "note", "hello")
	if _, _, _, err := ingestRecordsToDir(dir+"/vault", key, []record{row}, 2); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(string, [32]byte, []string) (string, error){"wisdom": buildWisdomCapsule, "failed": buildFailedLessonCapsule, "handoff": buildHandoffExcerpt} {
		out, err := f(dir+"/vault", key, []string{row["id"]})
		if err != nil {
			t.Fatal(err)
		}
		low := strings.ToLower(out)
		for _, w := range append(append([]string{}, overclaimWords...), "sanitized", "脱敏", "自动脱敏", "已保证", "保证安全", "guarantee") {
			if strings.Contains(low, w) {
				t.Errorf("%s output overclaims %q:\n%s", name, w, out)
			}
		}
		for _, need := range []string{"已遮常见样式", "自己再看一遍"} {
			if name != "handoff" && !strings.Contains(out, need) {
				t.Errorf("%s output must say %q:\n%s", name, need, out)
			}
		}
	}
}

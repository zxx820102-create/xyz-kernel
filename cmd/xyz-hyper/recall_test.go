package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func recallFixture(t *testing.T, data string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chain.tsv")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XYZ_CHAIN_TSV", path)
}

func TestRecallTerms(t *testing.T) {
	recallFixture(t, sampleHeader+"\nA\t林村许愿树场域\t目的地\tDNA复制\nB\t.*\t字面量\t光\n")
	for _, tc := range []struct {
		name string
		args []string
		code int
		key  string
	}{
		{"oversize", []string{strings.Repeat("a", 513)}, 2, ""},
		{"limit", []string{strings.Repeat("a", 512)}, 0, ""},
		{"newline", []string{"光\n"}, 2, ""},
		{"escape", []string{"\x1b[0m"}, 2, ""},
		{"format", []string{"a\u202eb"}, 2, ""},
		{"invalidUTF8", []string{"\xff"}, 2, ""},
		{"regexLiteral", []string{".*"}, 0, "B"},
		{"empty", []string{""}, 2, ""},
		{"blank", []string{" \u3000"}, 2, ""},
		{"missing", nil, 2, ""},
		{"extra", []string{"光", "光"}, 2, ""},
		{"absent", []string{"不会存在的词"}, 0, ""},
		{"Chinese", []string{"许愿"}, 0, "A"},
		{"ascii", []string{"dna"}, 0, "A"},
		{"partial", []string{"dn"}, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			if code := runRecall(tc.args, &out, &diag); code != tc.code {
				t.Fatalf("exit %d: %s", code, diag.String())
			}
			if tc.code != 0 {
				if out.Len() != 0 || !strings.HasPrefix(diag.String(), "usage: xyz-hyper recall") {
					t.Fatal("bad usage response")
				}
				return
			}
			var rows []chainHit
			if err := json.Unmarshal(out.Bytes(), &rows); err != nil || rows == nil || diag.Len() != 0 {
				t.Fatalf("invalid response %q: %v", out.String(), err)
			}
			if tc.key == "" {
				if len(rows) != 0 {
					t.Fatalf("unexpected matches: %v", rows)
				}
			} else if len(rows) != 1 || rows[0].Key != tc.key {
				t.Fatalf("wrong match: %v", rows)
			}
		})
	}
}

func TestRecallChainProjection(t *testing.T) {
	// The omitted columns must be neither searchable nor returned.
	// 收否 (column 15) must say 收, or the row is not indexed at all (A2CHAIN-1).
	recallFixture(t, chainHeader+"\nseg\tX\t起点\t终点\t能量"+strings.Repeat("\tOMITTED", 9)+"\t收\tOMITTED\n")
	var out, diag bytes.Buffer
	if runRecall([]string{"OMITTED"}, &out, &diag) != 0 || out.String() != "[]\n" {
		t.Fatal("indexed an unrelated column")
	}
	// The 收否 column itself is a gate, not searchable text: "收" is in no from/to/what.
	out.Reset()
	if runRecall([]string{"收"}, &out, &diag) != 0 || out.String() != "[]\n" {
		t.Fatal("indexed the 收否 column")
	}
	out.Reset()
	if runRecall([]string{"能量"}, &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	var got []map[string]string
	want := []map[string]string{{"key": "X", "from": "起点", "to": "终点", "what": "能量"}}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("unexpected output fields")
	}
}

func TestRecallRejectsNonChainAndPartialData(t *testing.T) {
	for _, input := range []string{
		"key\tfrom\tto\twhat\tprivate\nA\tx\ty\tz\tSECRET\n",
		sampleHeader + "\nA\tx\ty\tz\nB\tSECRET\n",
		sampleHeader + "\nA\tx\ty\tz\tSECRET\n",
		sampleHeader + "\nA\tx\ty\t" + strings.Repeat("x", 65536),
		sampleHeader + "\n" + strings.Repeat("A\tx\ty\tz\n", 16385),
		sampleHeader + "\n" + strings.Repeat("A\tx\ty\t"+strings.Repeat("x", 32768)+"\n", 32),
	} {
		recallFixture(t, input)
		var out, diag bytes.Buffer
		if code := runRecall([]string{"x"}, &out, &diag); code != 1 || out.Len() != 0 || strings.Contains(diag.String(), "SECRET") {
			t.Fatal("bad chain must fail without returning rows or raw text")
		}
	}
}

func TestRecallTT11Sample(t *testing.T) {
	if buildCommandTable()["recall"] == nil {
		t.Fatal("missing recall command")
	}
	t.Setenv("XYZ_CHAIN_TSV", filepath.Join("..", "..", "kernel", "testdata", "chain_sample.tsv"))
	var out, diag bytes.Buffer
	if runRecall([]string{"许愿"}, &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	var hits []chainHit
	if err := json.Unmarshal(out.Bytes(), &hits); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, h := range hits {
		keys = append(keys, h.Key)
	}
	if !reflect.DeepEqual(keys, []string{"CZ-2-2", "CZ-2-3", "CZ-2-5"}) {
		t.Fatalf("unexpected keys %v", keys)
	}
}

// recallChainRow builds one 16-column chain row; only key/from/to/what/收否 matter to recall.
func recallChainRow(key, from, to, what, accepted string) string {
	f := make([]string, 16)
	f[0], f[1], f[2], f[3], f[4], f[14] = "seg", key, from, to, what, accepted
	return strings.Join(f, "\t") + "\n"
}

// A2CHAIN-1: recall must not return rows the chain itself marks 不收 or 撤.
func TestRecallSkipsRejectedRows(t *testing.T) {
	recallFixture(t, chainHeader+"\n"+
		recallChainRow("OK1", "起点", "终点", "气体耗尽", "收")+
		recallChainRow("OK2", "起点", "终点", "气体耗尽", "收（11-26 长链新增）")+
		recallChainRow("OK3", "起点", "终点", "气体耗尽", "收；11-27 修句 repair-cmd2")+
		recallChainRow("NO1", "起点", "终点", "气体耗尽", "不收")+
		recallChainRow("NO2", "起点", "终点", "气体耗尽", "撤（12-11 chain-r4 审）")+
		recallChainRow("NO3", "起点", "终点", "气体耗尽", "")+
		recallChainRow("NO4", "起点", "终点", "气体耗尽", "候选"))
	var out, diag bytes.Buffer
	if runRecall([]string{"气体耗尽"}, &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	var hits []chainHit
	if err := json.Unmarshal(out.Bytes(), &hits); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, h := range hits {
		keys = append(keys, h.Key)
	}
	if !reflect.DeepEqual(keys, []string{"OK1", "OK2", "OK3"}) {
		t.Fatalf("recall returned non-included rows: %v", keys)
	}
}

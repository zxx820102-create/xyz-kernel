package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func TestChainHumanReach(t *testing.T) {
	dir := t.TempDir()
	src, links := filepath.Join(dir, "chain.tsv"), filepath.Join(dir, "links.tsv")
	rows := []string{chain.Header,
		chainRow("Z0", "Z0-1", "根", "甲", "撑"),
		chainRow("S", "mid", "甲", "乙", ""),
		chainRow("S", "h", "乙", "安慰", "撑"),
	}
	if err := os.WriteFile(src, []byte(strings.Join(rows, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(links, []byte("上条 key\t下条 key\t备注\nmid\th\t合成\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runChain([]string{"human-reach", src, "--links", links}, &out); err != nil {
		t.Fatal(err)
	}
	var got struct {
		SrcSHA    string
		Canonical struct {
			Mode                            string
			HumanSteps, Reached, ViaPending int
		}
		LegacyLinks struct {
			LinksSHA              string
			HumanSteps, ReachedZ0 int
			Breaks                []struct {
				Key                      string
				Count                    int
				ReachableInB, ViaPending bool
			}
		}
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	c, l := got.Canonical, got.LegacyLinks
	if len(got.SrcSHA) != 64 || c.Mode != "B" || c.HumanSteps != 1 || c.Reached != 1 || c.ViaPending != 1 {
		t.Fatalf("canonical: %s", &out)
	}
	if len(l.LinksSHA) != 64 || l.HumanSteps != 1 || l.ReachedZ0 != 0 || len(l.Breaks) != 1 ||
		l.Breaks[0].Key != "mid" || l.Breaks[0].Count != 1 || !l.Breaks[0].ReachableInB || !l.Breaks[0].ViaPending {
		t.Fatalf("legacy: %s", &out)
	}
	for _, args := range [][]string{
		{"human-reach", src}, {"human-reach", src, "--links"}, {"human-reach", src, "--links", ""},
		{"human-reach", src, "--links", links, "--links", links},
		{"human-reach", src, "--links", links, "--mode", "A"},
		{"human-reach", src, "--links", links, "--manifest"},
		{"human-reach", src, "--links", links + ".missing"}, {"human-reach", src, "--links", src},
		{"reach", src, "--links", links}, {"dag", src, "--links", links},
	} {
		out.Reset()
		if err := runChain(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("invalid args %q: %v, %q", args, err, out.String())
		}
	}
}

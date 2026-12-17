package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// 只追加的账（ledger.log）：register / assign / analyze / unblind 各记一行，
// 每行带上一行的哈希（哈希链）。结论写下时结论的哈希、种子、次数、分数表哈希就钉在账里；
// 之后改结论、挪走结论换种子重算、对调标签角色，都与账对不上而被拒。
// 账在同一个目录里，所以整本重写仍能骗过它——要彻底防，就把 register 与 analyze 打印的哈希
// （spec_sha256 / ledger_head）另记一份，并让钥匙保管方持有 key.sealed（它也记着 spec 的哈希）。

const trialLedgerName = "ledger.log"

type trialLedgerEntry struct {
	Event string
	KV    []string // k,v,k,v...
	Hash  string   // 这一行的链哈希（读账时填）
}

func (e trialLedgerEntry) Get(k string) string {
	for i := 0; i+1 < len(e.KV); i += 2 {
		if e.KV[i] == k {
			return e.KV[i+1]
		}
	}
	return ""
}

func trialLedgerLine(prev string, seq int, e trialLedgerEntry) (line, hash string) {
	var pairs []string
	for i := 0; i+1 < len(e.KV); i += 2 {
		pairs = append(pairs, e.KV[i]+"="+e.KV[i+1])
	}
	body := fmt.Sprintf("%d\t%s\t%s", seq, e.Event, strings.Join(pairs, ";"))
	hash = trialSHA([]byte(prev + "\n" + body))
	return body + "\t" + hash, hash
}

func parseTrialLedgerLine(line string) (trialLedgerEntry, error) {
	f := strings.Split(line, "\t")
	if len(f) != 4 {
		return trialLedgerEntry{}, errors.New("账行格式不对")
	}
	e := trialLedgerEntry{Event: f[1]}
	if f[2] != "" {
		for _, p := range strings.Split(f[2], ";") {
			kv := strings.SplitN(p, "=", 2)
			if len(kv) != 2 {
				return e, errors.New("账行字段格式不对")
			}
			e.KV = append(e.KV, kv[0], kv[1])
		}
	}
	return e, nil
}

// trialLedgerRead verifies the whole hash chain and returns the entries and the head hash.
func trialLedgerRead(root, id string) ([]trialLedgerEntry, string, error) {
	raw, err := os.ReadFile(trialFilePath(root, id, trialLedgerName))
	if err != nil {
		return nil, "", fmt.Errorf("没有账（%s）：这个试验不是用 register 登记的: %w", trialLedgerName, err)
	}
	var es []trialLedgerEntry
	head := "genesis"
	for i, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		e, perr := parseTrialLedgerLine(line)
		if perr != nil {
			return nil, "", fmt.Errorf("账第 %d 行: %w", i+1, perr)
		}
		want, h := trialLedgerLine(head, i+1, e)
		if want != line {
			return nil, "", fmt.Errorf("账被改动：第 %d 行与哈希链对不上", i+1)
		}
		e.Hash = h
		es, head = append(es, e), h
	}
	return es, head, nil
}

// trialLedgerAppend appends one entry (O_APPEND) after re-verifying the chain; returns the new head.
func trialLedgerAppend(root, id, event string, kv ...string) (string, error) {
	var es []trialLedgerEntry
	head := "genesis"
	if event != "register" {
		var err error
		if es, head, err = trialLedgerRead(root, id); err != nil {
			return "", err
		}
	}
	line, h := trialLedgerLine(head, len(es)+1, trialLedgerEntry{Event: event, KV: kv})
	f, err := os.OpenFile(trialFilePath(root, id, trialLedgerName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		f.Close()
		return "", err
	}
	return h, f.Close()
}

func trialLedgerFind(es []trialLedgerEntry, event string) *trialLedgerEntry {
	for i := range es {
		if es[i].Event == event {
			return &es[i]
		}
	}
	return nil
}

// trialLedgerHasHead reports whether a head hash you noted earlier is still a link of the
// chain: a rewritten ledger (even with a valid chain) cannot contain it.
func trialLedgerHasHead(root, id, head string) bool {
	raw, err := os.ReadFile(trialFilePath(root, id, trialLedgerName))
	return err == nil && strings.Contains(string(raw), "\t"+head+"\n")
}

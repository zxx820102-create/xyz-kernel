package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/zxx820102-create/xyz-kernel/kernel/atom"
)

func cmdAtom(args []string) {
	sub := argOr(args, 2, "formula")
	switch sub {
	case "formula":
		for _, a := range sampleAtoms() {
			fmt.Println(a.Formula())
		}
	case "check":
		if len(args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper atom check <atoms.jsonl>")
			os.Exit(1)
		}
		if err := runAtomCheck(args[3]); err != nil {
			fmt.Fprintf(os.Stderr, "atom check: %v\n", err)
			os.Exit(1)
		}
	case "append":
		if len(args) < 5 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper atom append <atoms.jsonl> <atom-json> [actor]")
			os.Exit(1)
		}
		var a atom.Atom
		if err := json.Unmarshal([]byte(args[4]), &a); err != nil {
			fmt.Fprintf(os.Stderr, "atom append json: %v\n", err)
			os.Exit(1)
		}
		if err := runAtomAppend(args[3], a, argOr(args, 5, "")); err != nil {
			fmt.Fprintf(os.Stderr, "atom append: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(a.Formula())
	case "merge":
		if len(args) < 5 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper atom merge <local.jsonl> <remote.jsonl> [self]")
			os.Exit(1)
		}
		rep, err := runAtomMerge(args[3], args[4], argOr(args, 5, ""))
		if err != nil {
			fmt.Fprintf(os.Stderr, "atom merge: %v\n", err)
			os.Exit(1)
		}
		reportAtomMerge(os.Stdout, os.Stderr, rep)
	case "view":
		if len(args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper atom view <atoms.jsonl> [where] [viewer]")
			os.Exit(1)
		}
		if err := runAtomView(args[3], argOr(args, 4, ""), argOr(args, 5, "")); err != nil {
			fmt.Fprintf(os.Stderr, "atom view: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Println("usage: xyz-hyper atom [formula | check <atoms.jsonl> | append <atoms.jsonl> <json> [actor] | merge <local.jsonl> <remote.jsonl> [self] | view <atoms.jsonl> [where] [viewer]]")
	}
}

// runAtomAppend appends one atom; actor (the caller's verified identity) is needed only to supersede a record.
func runAtomAppend(path string, a atom.Atom, actor string) error {
	if actor == "" {
		return atom.OpenLog(path).Append(a)
	}
	return atom.OpenLog(path).AppendAs(a, actor)
}

const atomMaxAge = 365 * 24 * time.Hour

func runAtomView(path, where, viewer string) error {
	cur, err := atom.OpenLog(path).Current()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	opts := atom.ViewOptions{Where: where, MaxItems: 5, Now: now, MaxAge: atomMaxAge, MinReviewers: 1, Viewer: viewer}
	res := atom.DistillView(cur, opts)
	for _, a := range res.Surfaced {
		fmt.Println(a.FormulaWithBond(a.EffectiveBondStrength(now, opts.MaxAge, opts.MinReviewers)))
	}
	for _, f := range res.Forks {
		fmt.Printf("FORK %s (%s): %d/%d branches shown\n", atom.SafeText(f.From), atom.SafeText(f.Relation), len(f.Branches), f.Total)
	}
	if res.Omitted > 0 {
		fmt.Printf("... %d omitted for quiet restraint\n", res.Omitted)
	}
	if res.Hidden > 0 {
		fmt.Printf("... %d hidden (no consent for this viewer, or retention closed)\n", res.Hidden)
	}
	return nil
}

// runAtomMerge checks the whole remote batch first and writes all accepted atoms in one locked,
// all-or-nothing append; on error nothing is written.
func runAtomMerge(localPath, remotePath, self string) (atom.MergeReport, error) {
	log := atom.OpenLog(localPath)
	loc, err := log.ReadAll()
	if err != nil {
		return atom.MergeReport{}, err
	}
	rem, unread, err := atom.OpenLog(remotePath).ReadAllWithStats()
	if err != nil {
		return atom.MergeReport{}, err
	}
	merged, rep := atom.MergeAtomsFor(loc, rem, atom.MergeOptions{Self: self, Now: time.Now().UTC()})
	rep.RemoteUnread = unread
	if err := log.AppendBatchAs(merged[len(loc):], ""); err != nil {
		return rep, fmt.Errorf("nothing written: %w", err)
	}
	return rep, nil
}

// reportAtomMerge prints the merge report as JSON and, when remote lines could not be read, says so on stderr.
func reportAtomMerge(stdout, stderr io.Writer, rep atom.MergeReport) {
	out, _ := json.Marshal(rep)
	fmt.Fprintln(stdout, string(out))
	if u := rep.RemoteUnread; u.Total() > 0 {
		fmt.Fprintf(stderr, "atom merge: %d remote lines could not be read and were not merged (%d corrupt, %d over %d bytes, %d cut off at end)\n",
			u.Total(), u.SkippedCorrupt, u.SkippedOversize, atom.MaxLogLineBytes, u.SkippedTruncated)
	}
	if n := len(rep.PendingCorrections); n > 0 {
		fmt.Fprintf(stderr, "atom merge: %d remote correction(s) point at local records and were not merged; the local records are unchanged. See pending_corrections in the output\n", n)
	}
}

func sampleAtoms() []atom.Atom {
	chainRow := []string{"Z0", "F2a", "前暴胀", "暴胀", "", "驱动", "early", "宇宙", "Inflation", "rev1", "假说", "ok", "过（Haiku）", "原句直说", "收", "conjectured to have driven cosmic inflation"}
	return []atom.Atom{
		atom.FromChainRow(chainRow, "物理因果"),
		atom.FromWish(atom.PublicWish{ID: "w1", Text: "愿今晚睡个好觉", CreatedAt: "sample", Hearts: 1}),
		atom.FromVaultRecord(atom.VaultRecord{ID: "v1", Source: "local", Role: "note", Text: "私密笔记", Volume: "vol-1"}),
		atom.FromWisdomCapsule(atom.SpiralCapsule{ID: "cap1", Tier: "medium-xyz", Domain: "healing", AuthorID: "a", Problem: "静默假成功", Method: "终态回滚+轻提示", Counterexample: "成功响应不应回滚", VerifiedBy: "b", ABGainPct: 14.5}),
		atom.FromFailedLesson(atom.SpiralFailure{CapsuleID: "cap2", Domain: "healing", Reason: "counterexample_failed"}),
	}
}

func runAtomCheck(path string) error {
	cur, err := atom.OpenLog(path).Current()
	if err != nil {
		return err
	}
	// Only ID, the check result and bond strengths: no From/To text, so self/deny, forget-now and expired
	// atoms are never shown here (use atom view with a viewer for content).
	now := time.Now().UTC()
	for _, a := range cur {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("%q: %w", a.ID, err)
		}
		fmt.Printf("%q ok [bond:%s eff:%s]\n", a.ID, a.BondStrength(), a.EffectiveBondStrength(now, atomMaxAge, 1))
	}
	return nil
}

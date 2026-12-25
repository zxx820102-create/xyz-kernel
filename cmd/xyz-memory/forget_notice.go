package main

import (
	"fmt"
	"slices"
	"strings"
)

// vaultRef says which vault a command in a notice must act on. A command that
// leaves --key and --dir out would reach the default vault instead.
type vaultRef struct{ key, dir string }

func (v vaultRef) flags() string {
	return " --key " + shellQuote(v.key) + " --dir " + shellQuote(v.dir)
}

// hiddenVol is a volume that still holds forgotten records, such as an old
// copy put back after forget. Their IDs stay out of every JSON reply: an ID
// fingerprints the forgotten text.
type hiddenVol struct {
	Volume string   `json:"volume"`
	IDs    []string `json:"-"`
}

func (s *vaultSnapshot) hiddenVolumes() []hiddenVol {
	byVol := map[string][]string{}
	for id, vols := range s.hidden {
		for _, v := range vols {
			byVol[v] = append(byVol[v], id)
		}
	}
	out := make([]hiddenVol, 0, len(byVol))
	for v, ids := range byVol {
		slices.Sort(ids)
		out = append(out, hiddenVol{Volume: v, IDs: ids})
	}
	slices.SortFunc(out, func(a, b hiddenVol) int { return strings.Compare(a.Volume, b.Volume) })
	return out
}

// noteHidden carries what the snapshot hid into a reply.
func (r *vaultSearchResult) noteHidden(s *vaultSnapshot) {
	r.Hidden, r.ReceiptsUnreadable = s.hiddenVolumes(), s.receiptErr
}

// 候选措辞，待项目负责人定。The warning comes first, then the command.
func forgetThisCopyHint(id string, v vaultRef) string {
	return "  要把它从旧卷清掉：这会永久删除、没法撤销（如果这句是你之后自己重新记下的，也会一起删掉）。 / To clear it from that volume: this deletes it permanently and cannot be undone (if you saved the sentence again yourself later, that copy goes too):\n" +
		"    " + cmdRef() + " forget " + id + v.flags() + "\n" +
		"  想把这句找回来：请你亲手运行 " + cmdRef() + " remember \"那句话\"" + v.flags() + "，记一次就能找回。 / To get it back, run it yourself: " + cmdRef() + " remember \"the sentence\"" + v.flags() + " saves it again.\n"
}

// unsureNotice is empty unless an import was too large to try every row against
// every receipt an older version left (see searchReceipts). 候选措辞，待项目负责人定。
func (r ingestResult) unsureNotice() string {
	if r.Unsure == 0 {
		return ""
	}
	return fmt.Sprintf("这次条数太多，有 %d 条没能和旧版留下的删除回执全部核对完，已照常存下；要是看到以前忘掉过的话，请再忘一次。 / Too many at once: %d were saved without being checked against every deletion receipt an older version left; if you see something you had forgotten, forget it again.\n", r.Unsure, r.Unsure)
}

// 候选措辞，待项目负责人定。
func (r ingestResult) blockedNotice(v vaultRef) string {
	if r.Blocked == 0 {
		return r.unsureNotice()
	}
	return r.unsureNotice() + fmt.Sprintf("有 %d 条之前忘掉过，这次批量导入没有带回（已算在上面的 skipped 里）。想记回哪一句，请你亲手运行：%s remember \"那句话\"%s / %d forgotten note(s) were not brought back by this bulk import (counted in skipped above). To save one again, run it yourself: %s remember \"the sentence\"%s\n",
		r.Blocked, cmdRef(), v.flags(), r.Blocked, cmdRef(), v.flags())
}

// 候选措辞，待项目负责人定。The preview of forgetting a copy that is hidden in an old volume.
func forgottenCopyPreview(id string, vols []string, v vaultRef) string {
	names := strings.Join(vols, "、")
	return fmt.Sprintf("id=%s\n这条已经忘记过，但旧卷 %s 里还留着一份（读的时候不显示）。继续删会把它从旧卷里永久删除，没法撤销；如果这句是你之后自己重新记下的，也会一起删掉。想找回它，请先不要删，亲手运行 %s remember \"那句话\"%s 记一次。 / This memory was already forgotten, but an old volume (%s) still holds a copy (it is not shown). Going on deletes it from that volume permanently and cannot be undone; if you saved the sentence again yourself later, that copy goes too. To get it back, do not delete: run %s remember \"the sentence\"%s once yourself.\n%s\n",
		id, names, cmdRef(), v.flags(), names, cmdRef(), v.flags(), forgetWarning)
}

// terminalNotice is for the owner's own terminal, so it may name IDs.
func (r vaultSearchResult) terminalNotice(v vaultRef) string {
	var b strings.Builder
	if r.ReceiptsUnreadable {
		b.WriteString(receiptUnreadableNotice)
	}
	for _, h := range r.Hidden {
		fmt.Fprintf(&b, "发现旧卷 %s 里还留着已忘记的内容，读的时候不会显示。 / An old volume (%s) still holds forgotten content; it is not shown.\n", h.Volume, h.Volume)
		for _, id := range h.IDs {
			b.WriteString(forgetThisCopyHint(id, v))
		}
	}
	return b.String()
}

// aiNotice goes into an AI transcript: volume names only, no ID, no path.
func (r vaultSearchResult) aiNotice() string {
	var b strings.Builder
	if r.ReceiptsUnreadable {
		b.WriteString(receiptUnreadableNotice)
	}
	for _, h := range r.Hidden {
		fmt.Fprintf(&b, "旧卷 %s 里还留着已忘记的内容，不会显示。要从旧卷清掉，请本人在终端运行 forget：这会永久删除、没法撤销；想找回这句，请本人亲手 remember 一次。 / Old volume %s still holds forgotten content; it is not shown. To clear it, the person runs forget in a terminal: this deletes permanently and cannot be undone; to get the sentence back, the person runs remember by hand once.\n", h.Volume, h.Volume)
	}
	return b.String()
}

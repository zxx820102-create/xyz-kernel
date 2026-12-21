package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// warnOut receives notices that must not change parseable stdout lines.
var warnOut io.Writer = os.Stderr

// staleVolume names a volume that still holds forgotten records, such as an
// old copy put back after forget. Its records are never returned.
type staleVolume struct {
	Volume string   `json:"volume"`
	IDs    []string `json:"ids"`
	// Unverified: forget may also delete a note saved again on purpose, as
	// for an ID forgotten by an older build, or one still readable elsewhere.
	Unverified bool `json:"unverified,omitempty"`
	// ListDamaged: the volume list cannot be read, so this copy is hidden outright.
	ListDamaged bool `json:"list_damaged,omitempty"`
}

func (s *vaultSnapshot) staleVolumes() []staleVolume {
	byVol := map[string][]string{}
	for id, vols := range s.hidden {
		for _, v := range vols {
			byVol[v] = append(byVol[v], id)
		}
	}
	out := make([]staleVolume, 0, len(byVol))
	for v, ids := range byVol {
		slices.Sort(ids)
		out = append(out, staleVolume{Volume: v, IDs: ids, ListDamaged: s.listDamaged, Unverified: !s.listDamaged && slices.ContainsFunc(ids, func(id string) bool { return s.unverified[id] })})
	}
	slices.SortFunc(out, func(a, b staleVolume) int { return strings.Compare(a.Volume, b.Volume) })
	return out
}

// 候选措辞，待 Zack 定。
const resavedCaveat = "如果这是你 forget 之后自己重新记回的，再运行 forget 会把它永久删掉。 / If you saved it again yourself after forgetting it, running forget will delete it for good.\n"

// 候选措辞，待 Zack 定。
const resavedNotice = "这句之前忘掉过，现在按你的意思重新记下。 / You had forgotten this one before; it is saved again now, as you asked.\n"

// 候选措辞，待 Zack 定。
const blockedNotice = "有 %d 条之前忘掉过，这次批量导入没有带回。想记回哪一句，请你亲手运行：xyz-memory remember \"那句话\"。 / %d forgotten note(s) were not brought back by this bulk import. To save one again, run it yourself: xyz-memory remember \"the sentence\".\n"

// 候选措辞，待 Zack 定。
const listDamagedNotice = "发现含已忘记内容的旧卷：%s。已忘记清单（forget-volumes.xyze）读不出来，这部分内容一律不显示，forget 先不做。如果有一句是你自己重新记回的，请再亲手 remember 一次就能找回。 / Found an old volume with forgotten content: %s. The forgotten-volumes list (forget-volumes.xyze) cannot be read, so that content stays hidden and forget is paused. If you saved a sentence again yourself, run remember on it once more by hand to get it back.\n"

// 候选措辞，待 Zack 定。
const listDamagedVaultNotice = "已忘记清单（forget-volumes.xyze）读不出来。已忘记的内容一律不显示；如果有一句是你自己重新记回的，请再亲手 remember 一次就能找回。库里还有删除回执时，forget 先不做（要继续删请加 --no-receipt）；没有回执时，forget 会自己换一份新清单，这次删的那句在所有副本里一律藏起来。 / The forgotten-volumes list (forget-volumes.xyze) cannot be read. Forgotten content stays hidden; if you saved a sentence again yourself, run remember on it once more by hand to get it back. While deletion receipts remain, forget is paused (add --no-receipt to go on deleting); with none left, forget starts a new list by itself and hides the sentence it deletes in every copy.\n"

// listLostNotice follows a forget that went on without a usable list.
// 候选措辞，待 Zack 定。
const listLostNotice = "已忘记清单（forget-volumes.xyze）找不到或读不出来，已重新建了一份。这句在所有副本里一律藏起来，之前忘掉的也仍然一律藏着；如果那份清单是你挪走的，可以放回库目录。 / The forgotten-volumes list (forget-volumes.xyze) was missing or unreadable, so a new one was started. This sentence stays hidden in every copy, and what was forgotten before stays hidden too; if you moved the old list away, you can put it back in the vault folder.\n"

// listNotice says the volume list is damaged when no old volume carries that
// message already (a vault with no stale copy, or no receipt left at all).
func (r vaultSearchResult) listNotice() string {
	if !r.ListDamaged || slices.ContainsFunc(r.StaleVolumes, func(v staleVolume) bool { return v.ListDamaged }) {
		return ""
	}
	return listDamagedVaultNotice
}

// 候选措辞，待 Zack 定。
const receiptUnreadableNotice = "删除回执读不出来，没法核对库里有没有已忘记的内容。 / The deletion receipts could not be read, so forgotten content was not checked.\n"

// staleNotice names IDs only for the owner's own terminal or Studio. MCP
// text reaches an AI transcript, and an ID fingerprints the forgotten text.
func staleNotice(vols []staleVolume, receiptErr bool) string {
	return staleNoticeText(vols, receiptErr, true)
}

func staleNoticeForAI(vols []staleVolume, receiptErr bool) string {
	return staleNoticeText(vols, receiptErr, false)
}

func staleNoticeText(vols []staleVolume, receiptErr, withIDs bool) string {
	var b strings.Builder
	if receiptErr {
		b.WriteString(receiptUnreadableNotice)
	}
	for _, v := range vols {
		if v.ListDamaged {
			fmt.Fprintf(&b, listDamagedNotice, v.Volume, v.Volume)
			continue
		}
		if !withIDs {
			// 候选措辞，待 Zack 定。
			fmt.Fprintf(&b, "发现含已忘记内容的旧卷：%s，建议再运行 forget 清掉。这部分内容不会显示。 / Found an old volume with forgotten content: %s. Run forget again to clear it. That content is not shown.\n", v.Volume, v.Volume)
		}
		for _, id := range v.IDs {
			if withIDs {
				// 候选措辞，待 Zack 定。
				fmt.Fprintf(&b, "发现含已忘记内容的旧卷：%s，建议再运行 forget 清掉（xyz-memory forget %s）。这部分内容不会显示。 / Found an old volume with forgotten content: %s. Run forget again to clear it (xyz-memory forget %s). That content is not shown.\n", v.Volume, id, v.Volume, id)
			}
		}
		if v.Unverified {
			b.WriteString(resavedCaveat)
		}
	}
	return b.String()
}

// 候选措辞，待 Zack 定。
func forgottenCopyPreview(id string, vols []string, unverified bool) string {
	names := strings.Join(vols, "、")
	caveat := ""
	if unverified {
		caveat = resavedCaveat
	}
	return fmt.Sprintf("id=%s\n这条已经忘记过，但旧卷 %s 里还留着一份（读的时候不会显示）。 / This memory was already forgotten, but an old volume (%s) still holds a copy (it is not shown).\n%s%s\n", id, names, names, caveat, forgetWarning)
}

// readableIn reports whether the vault in dir still returns id.
func readableIn(dir string, key [32]byte, id string) bool {
	snap, err := defaultVaultCache.snapshot(dir, key)
	return err == nil && snap.byID[id] != nil
}

// dropForgotten applies the receipts of the folder holding a capsule file, so
// show/list/find on an old volume inside the vault folder agree with the vault.
func dropForgotten(path string, key [32]byte, rows []record) []record {
	return dropForgottenAt(filepath.Dir(path), path, key, rows)
}

// dropForgottenForOut also applies the folder that merge --out lands in: a
// copy from outside must not bring a forgotten record into the vault.
func dropForgottenForOut(out, path string, key [32]byte, rows []record) []record {
	if dir := filepath.Dir(out); filepath.Clean(dir) != filepath.Clean(filepath.Dir(path)) {
		return dropForgottenAt(dir, path, key, rows)
	}
	return rows
}

// dropForgottenAt checks the byte fingerprint of the file at path against the
// receipts of dir.
func dropForgottenAt(dir, path string, key [32]byte, rows []record) []record {
	if receiptStamp(dir) == [3]os.FileInfo{} {
		return rows
	}
	forgotten, damaged, err := loadForgottenForRead(dir, key)
	if err != nil {
		fmt.Fprint(warnOut, receiptUnreadableNotice)
		return rows
	}
	var ids []string
	unverified := false
	fileHash := sync.OnceValues(func() (string, error) { return forgetFileHash(path) })
	kept := slices.DeleteFunc(rows, func(r record) bool {
		hit := forgotten.hides(r["id"], fileHash)
		if hit {
			ids = append(ids, r["id"])
			unverified = unverified || !forgotten.covers(r["id"]) || readableIn(dir, key, r["id"])
		}
		return hit
	})
	if len(ids) > 0 {
		fmt.Fprint(warnOut, staleNotice([]staleVolume{{Volume: filepath.Base(path), IDs: ids, Unverified: unverified && !damaged, ListDamaged: damaged}}, false))
	}
	return kept
}

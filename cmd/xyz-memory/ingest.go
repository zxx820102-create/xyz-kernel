package main

import (
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// ingestHow says where incoming records come from.
type ingestHow struct {
	perVol int
	byHand bool // the owner wrote them just now
	seats  []seatIndex
	// from is the vault a backup holds: its records keep the day they were saved
	// there, and it left out itself what was forgotten there.
	from *vaultSnapshot
	was  map[string]record // new ID -> record of the backup, see apart
}

// original is the record as the backup has it.
func (h ingestHow) original(r record) record {
	if was, ok := h.was[r["id"]]; ok {
		return was
	}
	return r
}

// savedAt is when the vault a backup holds took a record in; zero when that is
// not known there either.
func (h ingestHow) savedAt(id string) time.Time {
	if was, ok := h.was[id]; ok {
		id = was["id"]
	}
	t, _ := volumeTime(h.from.volOf[id])
	return t
}

func ingest(dir string, key [32]byte, incoming []record, how ingestHow) (res ingestResult, err error) {
	if how.perVol <= 0 || how.perVol > maxRecords {
		how.perVol = maxRecords
	}
	if err = core.MkdirPrivate(dir); err != nil {
		return res, errPublish
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return res, err
	}
	plan, err := planIngest(snap, incoming, how, &res)
	if err != nil {
		return res, err
	}
	// Retract before writing: if it fails nothing was saved and nothing changed.
	if len(res.Resaved) > 0 && retractForget(dir, key, res.Resaved) != nil {
		return ingestResult{}, errRetract
	}
	for _, day := range plan.bySavedAt(how) {
		if err := plan.write(dir, key, day.at, day.rows, how.perVol); err != nil {
			return res, err
		}
	}
	if len(plan.named) > 0 {
		_ = nameReceipts(dir, key, plan.named) // for later; this import did not need it
	}
	return res, nil
}

type savedRows struct {
	at   time.Time
	rows []record
}

// bySavedAt groups what is written by the time its volumes are to carry: one
// group for an import, one for each volume a backup had. A row that only adds
// to a stored entry goes into a volume of now, and the entry keeps its day.
func (p *ingestPlan) bySavedAt(how ingestHow) []savedRows {
	if how.from == nil {
		return []savedRows{{time.Now().UTC(), p.fresh}}
	}
	var out []savedRows
	index, now := map[time.Time]int{}, time.Now().UTC()
	for _, r := range p.fresh {
		at := now
		if !p.known[r["id"]] {
			at = how.savedAt(r["id"])
		}
		i, ok := index[at]
		if !ok {
			i = len(out)
			index[at], out = i, append(out, savedRows{at: at})
		}
		out[i].rows = append(out[i].rows, r)
	}
	return out
}

func (p *ingestPlan) write(dir string, key [32]byte, at time.Time, rows []record, perVol int) error {
	for start := 0; start < len(rows); {
		end := min(start+perVol, len(rows))
		raw, err := encodeRows(rows[start:end])
		for err != nil && end-start > 1 {
			end = start + (end-start)/2
			raw, err = encodeRows(rows[start:end])
		}
		if err != nil {
			return err
		}
		if err := seal(formatConflictFreeVolumeName(dir, raw, at), key, raw); err != nil {
			return err
		}
		for _, r := range rows[start:end] {
			if !p.known[r["id"]] {
				p.res.Added++
			}
		}
		p.res.Written++
		start = end
	}
	return nil
}

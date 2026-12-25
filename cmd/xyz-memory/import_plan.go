package main

import "maps"

// ingestPlan is what one import writes, worked out before anything is written.
type ingestPlan struct {
	*recogniser
	res      *ingestResult
	existing map[string]record
	firstOf  map[messageKey]string // of the rows this import adds
	changed  map[string]bool       // short IDs that a change names, stored or coming in
	fresh    []record
	known    map[string]bool // IDs in fresh that are not a new record for the person
	// Only for a backup: what it brings that was forgotten on another computer,
	// and what cannot be told.
	refused, doubtful func(r record) bool
}

// planIngest decides which incoming records are new, which only add a time,
// title or conversation to a stored one (the merged record is what is written),
// and which are skipped. It fills the counters in res.
func planIngest(snap *vaultSnapshot, incoming []record, how ingestHow, res *ingestResult) (*ingestPlan, error) {
	all, forgot := snap.forgotten.asker(), snap.forgotten.asker()
	if how.byHand || how.from != nil { // the person's own doing, not what an old file happens to hold
		forgot = snap.forgotten.hider()
	}
	for _, r := range incoming {
		if !r.valid() {
			return nil, errFormat
		}
	}
	incoming = how.apart(snap, incoming)
	p := &ingestPlan{recogniser: recognise(snap, incoming, forgot, how.seats), res: res, existing: maps.Clone(snap.byID),
		firstOf: map[messageKey]string{}, changed: maps.Clone(snap.named), known: map[string]bool{},
		refused:  func(r record) bool { return how.from != nil && all.refuses(how.original(r), how.savedAt(r["id"])) },
		doubtful: func(r record) bool { return how.from != nil && all.mayMiss(r) }}
	res.Unsure = p.unsure
	nameUpdates(p.changed, incoming)
	for _, r := range incoming {
		id := r["id"]
		if p.have[id] {
			res.Skipped++
			continue
		}
		forgotten := p.forgot.has(id) && !snap.holds(id) // elsewhere, but still here
		if p.gone[id] || (forgotten && !how.byHand) {
			res.Skipped++
			res.Blocked++
			continue
		}
		if forgotten {
			res.Resaved = append(res.Resaved, id)
			if olds := snap.hiddenRows[id]; len(olds) > 0 {
				if err := returns(olds); err != nil {
					return nil, err
				}
				res.Added++
				continue
			}
		}
		if err := p.add(r); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// returns: an old copy comes back the moment the receipt row goes: it is the
// same sentence, so it is the one that stays. A second, different record under
// one ID would lock the vault; copies that disagree with each other would too,
// so nothing is done then.
func returns(olds []record) error {
	acc := olds[0]
	for _, o := range olds[1:] {
		var ok bool
		if acc, ok = mergeRecords(acc, o); !ok {
			return errDirConflict
		}
	}
	return nil
}

func nameUpdates(named map[string]bool, rows []record) {
	for _, r := range rows {
		_, replaces := parseUpdate(r)
		for _, short := range replaces {
			named[short] = true
		}
	}
}

// add settles one row that was not forgotten.
func (p *ingestPlan) add(own record) error {
	written := false
	for _, id := range p.also[own["id"]] {
		wrote, err := p.fill(id, own)
		if err != nil {
			return err
		}
		written = written || wrote
	}
	if _, twin := p.snap.twinOf[own["id"]]; twin {
		if !written {
			p.res.Skipped++
		}
		return nil
	}
	r := p.stored(own)
	if _, exists := p.existing[r["id"]]; exists {
		wrote, err := p.fill(r["id"], r)
		if err != nil {
			return err
		}
		if !wrote && !written {
			p.res.Skipped++
		}
		p.keepNamed(own, p.existing[r["id"]])
		return nil
	}
	if key, ok := r.messageKey(); ok {
		first, repeated := p.snap.firstOf[key]
		if !repeated {
			first, repeated = p.firstOf[key]
		}
		if repeated { // the same message once more, under a third ID
			p.res.Skipped++
			p.keepNamed(own, p.existing[first])
			return nil
		}
	}
	if p.refused(r) {
		p.res.Skipped++
		p.res.Blocked++
		return nil
	}
	if p.doubtful(r) {
		p.res.Unsure++
	}
	if key, ok := r.messageKey(); ok {
		p.firstOf[key] = r["id"]
	}
	p.existing[r["id"]] = r
	p.fresh = append(p.fresh, r)
	return nil
}

// fill gives the stored record what r knows and it does not, and reports
// whether there was anything.
func (p *ingestPlan) fill(id string, r record) (bool, error) {
	r = maps.Clone(r)
	r["id"], r["source"] = id, p.existing[id]["source"]
	merged, ok := mergeRecords(p.existing[id], r)
	if !ok {
		return false, errDirConflict
	}
	if len(merged) == len(p.existing[id]) {
		return false, nil
	}
	p.existing[id], p.known[id] = merged, true
	p.fresh = append(p.fresh, merged)
	p.res.Enriched++
	return true, nil
}

// keepNamed stores a copy the vault already has under another ID when a change
// names this ID ("replaces id:..."): the two are read as one message, and the
// change goes on counting.
func (p *ingestPlan) keepNamed(own, as record) {
	id := own["id"]
	key, ok := own.messageKey()
	if same, _ := as.messageKey(); !ok || same != key || id == as["id"] || !p.changed[id[:shortIDLen]] || p.known[id] {
		return
	}
	p.known[id] = true
	p.fresh = append(p.fresh, own)
}

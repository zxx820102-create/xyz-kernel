package main

import (
	"encoding/json"
	"os"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

// The wish response may carry the road from the chain root to the wish
// ("lineage"), but only when this machine's config turns it on. Default off:
// without the switch the response bytes are exactly the CareWish JSON.
const wishLineageSwitch = "XYZ_WISH_LINEAGE"

// loadWishLineage computes the lineage once, at startup. Any failure means off,
// never a half answer.
func loadWishLineage() *chain.Lineage {
	if os.Getenv(wishLineageSwitch) != "1" {
		return nil
	}
	path := os.Getenv("XYZ_CHAIN_TSV")
	info, err := os.Stat(path)
	if path == "" || err != nil || !info.Mode().IsRegular() || info.Size() > maxChainBytes {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	t, err := chain.Load(raw)
	if err != nil {
		return nil
	}
	l, err := t.WishLineage()
	if err != nil {
		return nil
	}
	return &l
}

// wishResponse is the value to encode for POST /api/wish.
func wishResponse(value any, lineage *chain.Lineage) (any, error) {
	if lineage == nil {
		return value, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields["lineage"], err = json.Marshal(lineage); err != nil {
		return nil, err
	}
	return fields, nil
}

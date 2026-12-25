package kernel

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DistributedWishSea demonstrates the LEGO-brick composition of 4 core civilization modules:
//   - Memory (UnifiedUltimateStore): crash-safe disk persistence + Golden Encryption Boundary
//   - Commons (WishCommons): voluntary Wish <-> Offer matching + wish-maker-only confirmation
//   - Connect (FastMerkleTrie): O(log N) decentralized public delta sync across nodes
//   - Genome (.xyz v2.0): portable self-verifying snapshot export
//
// Strict Privacy Invariant:
//   - Public wishes join the Merkle Delta Sync tree and replicate across the global Wish Sea.
//   - Private wishes are sealed with AES-256-GCM at rest in UnifiedUltimateStore and NEVER enter
//     the public Merkle sync tree!
type DistributedWishSea struct {
	store   *UnifiedUltimateStore
	commons *WishCommons
	pubTrie *FastMerkleTrie
	pubLog  string

	mu       sync.Mutex // 保护 pubOrder/pubSeen 与公开日志的追加
	pubOrder []string   // 公开愿 ID，按日志首次出现的顺序，去重
	pubSeen  map[string]bool
}

func OpenDistributedWishSea(dir string, masterKey *[32]byte) (*DistributedWishSea, error) {
	st, err := OpenUnifiedUltimateStore(filepath.Join(dir, "store"), 16, masterKey)
	if err != nil {
		return nil, err
	}
	d := &DistributedWishSea{
		store:   st,
		commons: NewWishCommons(),
		pubTrie: NewFastMerkleTrie(),
		pubLog:  filepath.Join(dir, "public_wishes.jsonl"),
		pubSeen: make(map[string]bool),
	}
	// Replay persisted public wishes on cold restart；坏行/读失败不再静默跳过，拒绝启动；
	// 已撤回/遗忘的键由盘上索引决定不再复活。
	err = scanWishLog(d.pubLog, func(line string) error {
		var w CommonsWish
		if err := json.Unmarshal([]byte(line), &w); err != nil {
			return err
		}
		if w.ID == "" {
			return fmt.Errorf("缺少 id")
		}
		if !st.restorePublic("wish/"+w.ID, []byte(line)) {
			return nil
		}
		d.commons.mu.Lock()
		if old, ok := d.commons.wishes[w.ID]; ok && old.Fulfilled && !w.Fulfilled {
			// 已实现是单向的：旧版本曾在已实现之后又追加一行"未实现"，回放时不让它抹掉
			w.Fulfilled, w.HelperID = true, old.HelperID
		}
		d.commons.wishes[w.ID] = &w
		d.commons.mu.Unlock()
		d.noteOrderLocked(w.ID)
		d.pubTrie.Put("wish/"+w.ID, []byte(line))
		return nil
	})
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	d.pubTrie.Commit()
	return d, nil
}

// noteOrderLocked 记下公开愿 ID 的首次出现顺序（调用方持 d.mu，或在单线程的 Open 里）。
func (d *DistributedWishSea) noteOrderLocked(id string) {
	if !d.pubSeen[id] {
		d.pubSeen[id] = true
		d.pubOrder = append(d.pubOrder, id)
	}
}

// PublicWishes 返回当前所有公开愿：按日志里首次出现的顺序，同 ID 只留一条（取最新状态）。
func (d *DistributedWishSea) PublicWishes() []CommonsWish {
	d.mu.Lock()
	ids := append([]string(nil), d.pubOrder...)
	d.mu.Unlock()
	d.commons.mu.RLock()
	defer d.commons.mu.RUnlock()
	out := make([]CommonsWish, 0, len(ids))
	for _, id := range ids {
		if w, ok := d.commons.wishes[id]; ok && w.Public {
			out = append(out, *w)
		}
	}
	return out
}

// PostWishDurable persists a wish obeying the Golden Encryption Boundary:
//   - public=true  -> written to public wish log, 16-shard compressed store, AND Merkle Delta Sync tree.
//   - public=false -> encrypted at rest via AES-256-GCM in UnifiedUltimateStore; NEVER enters public sync!
func (d *DistributedWishSea) PostWishDurable(wisherID, tag, desc string, public bool) (CommonsWish, error) {
	return d.commons.PostWish(wisherID, tag, desc, public, func(w CommonsWish) error {
		b, err := json.Marshal(w)
		if err != nil {
			return err
		}
		if !w.Public {
			_, err = d.store.PutPrivate("priv_wish/"+w.ID, b)
			return err
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if err := d.publishPublic(w.ID, b, func() error {
			_, err := d.store.PutPublic("wish/"+w.ID, b)
			return err
		}); err != nil {
			return err
		}
		d.noteOrderLocked(w.ID)
		return nil
	})
}

// ConfirmFulfilledDurable records wish-maker-only fulfillment and propagates the update into the public Merkle tree.
func (d *DistributedWishSea) ConfirmFulfilledDurable(wishID, callerID, helperID string) (CommonsWish, error) {
	return d.commons.ConfirmFulfilled(wishID, callerID, helperID, func(w CommonsWish) error {
		if !w.Public {
			return nil
		}
		b, err := json.Marshal(w)
		if err != nil {
			return err
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if err := d.publishPublic(w.ID, b, func() error {
			_, err := d.store.PutPublic("wish/"+w.ID, b)
			return err
		}); err != nil {
			return err
		}
		d.noteOrderLocked(w.ID)
		return nil
	})
}

func (d *DistributedWishSea) publishPublic(id string, b []byte, index func() error) error {
	if err := appendWishRecord(d.pubLog, b, 0644, index); err != nil {
		return err
	}
	d.pubTrie.Put("wish/"+id, b)
	d.pubTrie.Commit()
	return nil
}

// ExportPublicSeaToXYZ seals the public Wish Sea into a portable universal .xyz v2.0 capsule.
func (d *DistributedWishSea) ExportPublicSeaToXYZ(outPath, author string) (PortableCapsule, error) {
	store := NewContentBlobStore()
	layer := NewBaseCoWLayer("wish-sea-main", store)
	layer.Author = author
	for k, val := range d.pubTrie.items {
		layer.Write(k+".json", val)
	}
	return ExportCoWToCapsule(outPath, []*CoWLayer{layer}, store)
}

// LookupWish returns a copy of one wish as the commons knows it (public or private). Callers decide
// what may be shown: a private wish must not be revealed on any public-facing route.
func (d *DistributedWishSea) LookupWish(wishID string) (CommonsWish, bool) {
	d.commons.mu.RLock()
	defer d.commons.mu.RUnlock()
	w, ok := d.commons.wishes[wishID]
	if !ok {
		return CommonsWish{}, false
	}
	return *w, true
}

// ReadPublicWish reads one PUBLIC wish back through the unified store (disk index first, then hot cache,
// then the compressed mesh with SHA-256 check). Forgotten, private and unknown ids all answer false.
func (d *DistributedWishSea) ReadPublicWish(wishID string) (CommonsWish, bool) {
	b, _, ok := d.store.GetPublic("wish/" + wishID)
	if !ok {
		return CommonsWish{}, false
	}
	var w CommonsWish
	if json.Unmarshal(b, &w) != nil || w.ID != wishID || !w.Public {
		return CommonsWish{}, false
	}
	return w, true
}

// RegisterOffer records a voluntary offer of help for a tag.
func (d *DistributedWishSea) RegisterOffer(helperID, tag string, capacity int) (CommonsOffer, error) {
	return d.commons.RegisterOffer(helperID, tag, capacity)
}

// MatchHelpers lists voluntary helpers for a PUBLIC wish. A private wish answers exactly like a missing
// one, so the offer list (which carries the wish's tag) can never reveal that a private wish exists.
func (d *DistributedWishSea) MatchHelpers(wishID string) ([]CommonsOffer, error) {
	if w, ok := d.LookupWish(wishID); !ok || !w.Public {
		return nil, fmt.Errorf("ERR_WISH_NOT_FOUND")
	}
	return d.commons.MatchHelpers(wishID)
}

// WithdrawWishDurable lets the wish-maker (and only the wish-maker) take their own wish back for good.
// Public: a tombstone for "wish/<id>" is written to the shard WAL first (so a restart cannot bring it
// back), then the line leaves the public log and the Merkle tree. Private: the sealed record is dropped
// from private_at_rest.wal. Either way the wish leaves the live commons.
func (d *DistributedWishSea) WithdrawWishDurable(wishID, callerID string) error {
	w, ok := d.LookupWish(wishID)
	if !ok {
		// Private wishes are intentionally NOT loaded into the public in-memory index on restart.
		// Decrypt on-demand by ID to verify ownership, then drop from private_at_rest.wal.
		if raw, err := d.store.GetPrivate("priv_wish/" + wishID); err == nil {
			var pw CommonsWish
			if json.Unmarshal(raw, &pw) == nil && !pw.Public && pw.ID == wishID {
				w, ok = pw, true
			}
		}
	}
	if !ok {
		return fmt.Errorf("ERR_WISH_NOT_FOUND")
	}
	if callerID != w.WisherID {
		return fmt.Errorf("ERR_ONLY_WISHER_CAN_WITHDRAW")
	}
	var firstErr error
	if w.Public {
		if err := d.store.Forget("wish/" + w.ID); err != nil {
			return err
		}
		if err := d.dropFromPublicLog(w.ID); err != nil {
			firstErr = err
		}
		fresh := NewFastMerkleTrie()
		for k, val := range d.pubTrie.items {
			if k != "wish/"+w.ID {
				fresh.Put(k, val)
			}
		}
		fresh.Commit()
		d.pubTrie = fresh
	} else if err := d.store.ForgetPrivate("priv_wish/" + w.ID); err != nil {
		return err
	}
	d.commons.mu.Lock()
	delete(d.commons.wishes, w.ID)
	d.commons.mu.Unlock()
	return firstErr
}

// dropFromPublicLog rewrites public_wishes.jsonl without any line of wishID (same line format, atomic replace).
func (d *DistributedWishSea) dropFromPublicLog(wishID string) error {
	raw, err := os.ReadFile(d.pubLog)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var kept strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		var w CommonsWish
		if json.Unmarshal([]byte(line), &w) == nil && w.ID == wishID {
			continue
		}
		kept.WriteString(line)
		kept.WriteByte('\n')
	}
	tmp := fmt.Sprintf("%s.tmp.%d", d.pubLog, os.Getpid())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, wErr := f.WriteString(kept.String())
	if wErr == nil {
		wErr = f.Sync()
	}
	if cErr := f.Close(); wErr == nil {
		wErr = cErr
	}
	if wErr != nil {
		return wErr
	}
	return os.Rename(tmp, d.pubLog)
}

// Checkpoint compacts the store (and lets weak Hebbian links fade) so the next cold start is fast.
func (d *DistributedWishSea) Checkpoint() error {
	return d.store.Checkpoint()
}

// ReadPrivateWish decrypts one sealed private wish with the live master key (fail-closed on a wrong key).
func (d *DistributedWishSea) ReadPrivateWish(wishID string) ([]byte, error) {
	return d.store.GetPrivate("priv_wish/" + wishID)
}

// PrivateWishes decrypts every sealed private wish, oldest first, for the owner at this machine.
// unreadable counts the records this key cannot open, so a caller never passes a short list off as complete.
func (d *DistributedWishSea) PrivateWishes() (wishes []CommonsWish, unreadable int) {
	for _, key := range d.store.PrivateKeys() {
		if !strings.HasPrefix(key, "priv_wish/") {
			continue
		}
		var w CommonsWish
		if raw, err := d.store.GetPrivate(key); err != nil || json.Unmarshal(raw, &w) != nil {
			unreadable++
			continue
		}
		wishes = append(wishes, w)
	}
	return wishes, unreadable
}

func (d *DistributedWishSea) PublicRootHex() string {
	r := d.pubTrie.RootHash()
	return fmt.Sprintf("%x", r[:8])
}

func (d *DistributedWishSea) Close() error {
	return d.store.Close()
}

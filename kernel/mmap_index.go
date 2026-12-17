package kernel

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MmapZeroCopyIndex is a self-contained, zero-dependency, memory-mapped (mmap) binary index
// designed for microsecond cold-start and nanosecond O(1) lookup with cryptographic integrity:
//
// Binary Layout (little-endian, page-aligned friendly):
//
//	[0..8)       Magic "XYZMIDX1"
//	[8..12)      Version uint32 (=1)
//	[12..16)     BucketCount uint32 (power of 2)
//	[16..20)     EntryCount uint32
//	[20..24)     Reserved uint32
//	[24..56)     SHA-256 digest of [56..EOF) for fail-closed tamper/corruption detection
//	[56..8248)   8192-byte L1-cache-resident FastBloom64K bitset (1024 uint64 words)
//	[8248..EOF)  Open-addressed hash table: BucketCount slots of 16 bytes each:
//	               [0..8)  KeyHash uint64 (FNV-1a 64-bit, 0 = empty slot)
//	               [8..12) DocID uint32
//	               [12..16) Count uint32 (posting count / frequency)
//
// Cold start maps the file directly into virtual memory (0 JSON parse, 0 heap copy of buckets).
type MmapZeroCopyIndex struct {
	file        *os.File
	data        []byte
	isMapped    bool
	bucketCount uint32
	entryCount  uint32
	bucketMask  uint64
}

const (
	mmapMagic       = "XYZMIDX1"
	mmapHeaderSize  = 56
	mmapBloomOffset = 56
	mmapBloomBytes  = 8192
	mmapTableOffset = mmapBloomOffset + mmapBloomBytes // 8248
	mmapSlotSize    = 16
)

func fnv64a(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	if h == 0 {
		h = 1 // 0 is reserved for empty hash slot
	}
	return h
}

// BuildMmapIndexFile compiles a token->(docID,count) corpus into a crash-safe, SHA-256 verified
// binary index file using temp-file + fsync + atomic rename.
func BuildMmapIndexFile(path string, tokens []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Deduplicate and count tokens
	type entry struct {
		hash  uint64
		docID uint32
		count uint32
	}
	seen := make(map[uint64]int, len(tokens))
	entries := make([]entry, 0, len(tokens))
	var bloom FastBloom64K

	for i, raw := range tokens {
		tok := strings.ToLower(strings.TrimSpace(raw))
		if tok == "" {
			continue
		}
		bloom.Add(tok)
		kh := fnv64a(tok)
		if pos, ok := seen[kh]; ok {
			entries[pos].count++
		} else {
			seen[kh] = len(entries)
			entries = append(entries, entry{hash: kh, docID: uint32(i), count: 1})
		}
	}

	// Pick power-of-2 bucket count with <= 50% load factor for guaranteed O(1) probing
	bucketCount := uint32(16)
	for int(bucketCount) < len(entries)*2+16 {
		bucketCount <<= 1
	}
	mask := uint64(bucketCount - 1)

	totalSize := mmapTableOffset + int(bucketCount)*mmapSlotSize
	buf := make([]byte, totalSize)

	// Write 8KB L1 Bloom filter
	for i := 0; i < 1024; i++ {
		binary.LittleEndian.PutUint64(buf[mmapBloomOffset+i*8:mmapBloomOffset+(i+1)*8], bloom.bits[i])
	}

	// Populate open-addressed linear-probing hash table
	for _, e := range entries {
		slot := e.hash & mask
		for {
			off := mmapTableOffset + int(slot)*mmapSlotSize
			existing := binary.LittleEndian.Uint64(buf[off : off+8])
			if existing == 0 {
				binary.LittleEndian.PutUint64(buf[off:off+8], e.hash)
				binary.LittleEndian.PutUint32(buf[off+8:off+12], e.docID)
				binary.LittleEndian.PutUint32(buf[off+12:off+16], e.count)
				break
			}
			slot = (slot + 1) & mask
		}
	}

	// Compute SHA-256 over [56..EOF) and write header
	bodySum := sha256.Sum256(buf[mmapHeaderSize:])
	copy(buf[0:8], mmapMagic)
	binary.LittleEndian.PutUint32(buf[8:12], 1)
	binary.LittleEndian.PutUint32(buf[12:16], bucketCount)
	binary.LittleEndian.PutUint32(buf[16:20], uint32(len(entries)))
	binary.LittleEndian.PutUint32(buf[20:24], 0)
	copy(buf[24:56], bodySum[:])

	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(buf); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// OpenMmapIndex maps the binary index file directly into memory (zero heap deserialization).
// If verifyChecksum is true, validates the SHA-256 body integrity fail-closed before serving queries.
func OpenMmapIndex(path string, verifyChecksum bool) (*MmapZeroCopyIndex, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	size := int(st.Size())
	if size < mmapTableOffset {
		_ = f.Close()
		return nil, fmt.Errorf("ERR_MMAP_IDX_TRUNCATED")
	}
	data, mapped, err := mapFileReadOnly(f, size)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if string(data[0:8]) != mmapMagic {
		_ = unmapFileReadOnly(data, mapped)
		_ = f.Close()
		return nil, fmt.Errorf("ERR_MMAP_IDX_BAD_MAGIC")
	}
	bucketCount := binary.LittleEndian.Uint32(data[12:16])
	entryCount := binary.LittleEndian.Uint32(data[16:20])
	if bucketCount == 0 || (bucketCount&(bucketCount-1)) != 0 {
		_ = unmapFileReadOnly(data, mapped)
		_ = f.Close()
		return nil, fmt.Errorf("ERR_MMAP_IDX_BAD_BUCKETS")
	}
	wantSize := mmapTableOffset + int(bucketCount)*mmapSlotSize
	if size != wantSize {
		_ = unmapFileReadOnly(data, mapped)
		_ = f.Close()
		return nil, fmt.Errorf("ERR_MMAP_IDX_SIZE_MISMATCH")
	}
	if verifyChecksum {
		gotSum := sha256.Sum256(data[mmapHeaderSize:])
		for i := 0; i < 32; i++ {
			if data[24+i] != gotSum[i] {
				_ = unmapFileReadOnly(data, mapped)
				_ = f.Close()
				return nil, fmt.Errorf("ERR_MMAP_IDX_CHECKSUM_MISMATCH")
			}
		}
	}
	return &MmapZeroCopyIndex{
		file:        f,
		data:        data,
		isMapped:    mapped,
		bucketCount: bucketCount,
		entryCount:  entryCount,
		bucketMask:  uint64(bucketCount - 1),
	}, nil
}

// Close unmaps the memory region and closes the underlying file descriptor.
func (m *MmapZeroCopyIndex) Close() error {
	var err1, err2 error
	if m.data != nil {
		err1 = unmapFileReadOnly(m.data, m.isMapped)
		m.data = nil
	}
	if m.file != nil {
		err2 = m.file.Close()
		m.file = nil
	}
	if err1 != nil {
		return err1
	}
	return err2
}

// LookupZeroCopy queries the mmap'd binary index in O(1) time with 0 heap allocations.
// Optimized #1 Hub (7-file blast radius): single-pass mixHashesFoldASCII computes all 3 Bloom bits
// AND the 64-bit FNV-1a table key hash in ONE pass over the token bytes (eliminating 2nd pass!).
func (m *MmapZeroCopyIndex) LookupZeroCopy(token string) (docID uint32, count uint32, found bool) {
	h1, h2, h3, kh := mixHashesFoldASCII(token)
	w1 := binary.LittleEndian.Uint64(m.data[mmapBloomOffset+(h1>>6)*8 : mmapBloomOffset+(h1>>6+1)*8])
	if (w1 & (1 << (h1 & 63))) == 0 {
		return 0, 0, false
	}
	w2 := binary.LittleEndian.Uint64(m.data[mmapBloomOffset+(h2>>6)*8 : mmapBloomOffset+(h2>>6+1)*8])
	if (w2 & (1 << (h2 & 63))) == 0 {
		return 0, 0, false
	}
	w3 := binary.LittleEndian.Uint64(m.data[mmapBloomOffset+(h3>>6)*8 : mmapBloomOffset+(h3>>6+1)*8])
	if (w3 & (1 << (h3 & 63))) == 0 {
		return 0, 0, false
	}
	slot := kh & m.bucketMask
	for probe := uint32(0); probe < m.bucketCount; probe++ {
		off := mmapTableOffset + int(slot)*mmapSlotSize
		existing := binary.LittleEndian.Uint64(m.data[off : off+8])
		if existing == 0 {
			return 0, 0, false
		}
		if existing == kh {
			return binary.LittleEndian.Uint32(m.data[off+8 : off+12]),
				binary.LittleEndian.Uint32(m.data[off+12 : off+16]),
				true
		}
		slot = (slot + 1) & m.bucketMask
	}
	return 0, 0, false
}

package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WorkspaceAckEntry represents one universal, OS-agnostic receipt record from any XYZ workspace's
// truth/ack.tsv ledger (host paths are sanitized to portable basenames when exported!).
type WorkspaceAckEntry struct {
	Timestamp string `json:"ts"`
	Actor     string `json:"actor"`
	State     string `json:"state"`
	Artifact  string `json:"artifact"`
	SHA8      string `json:"sha8"`
	Summary   string `json:"summary"`
}

// WorkspaceSnapshot captures the verified live state of ANY local or remote XYZ workspace
// (macOS, Linux, Windows) without hardcoding any machine-specific paths in kernel code.
type WorkspaceSnapshot struct {
	AckCount      int                 `json:"ack_count"`
	SparkCount    int                 `json:"spark_count"`
	ActorCounts   map[string]int      `json:"actor_counts"`
	StateCounts   map[string]int      `json:"state_counts"`
	LedgerRootHex string              `json:"ledger_root_hex"`
	RecentAcks    []WorkspaceAckEntry `json:"recent_acks"`
}

// WorkspaceAdapter is the universal cross-platform interface allowing the portable XYZ kernel
// to attach to any host's real workspace directory (macOS / Linux / Windows / cloud mount).
type WorkspaceAdapter interface {
	InspectLiveWorkspace() (WorkspaceSnapshot, error)
	ExportPortableTruthCapsule(outXYZPath string) (PortableCapsule, error)
}

// LocalFSWorkspaceBridge attaches the universal XYZ kernel to a runtime-supplied directory root
// (e.g., via XYZ_WORKSPACE_ROOT env var or CLI flag; NEVER hardcoded in source!).
type LocalFSWorkspaceBridge struct {
	RootDir string
}

// NewLocalFSWorkspaceBridge creates a cross-platform adapter bound to `rootDir`.
func NewLocalFSWorkspaceBridge(rootDir string) (*LocalFSWorkspaceBridge, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("ERR_EMPTY_WORKSPACE_ROOT")
	}
	return &LocalFSWorkspaceBridge{RootDir: filepath.Clean(rootDir)}, nil
}

// InspectLiveWorkspace reads truth/ack.tsv and truth/sparks.jsonl read-only, sanitizes host paths
// to portable basenames, and computes a deterministic SHA-256 ledger Merkle root.
func (b *LocalFSWorkspaceBridge) InspectLiveWorkspace() (WorkspaceSnapshot, error) {
	snap := WorkspaceSnapshot{
		ActorCounts: make(map[string]int),
		StateCounts: make(map[string]int),
	}
	h := sha256.New()
	ackPath := filepath.Join(b.RootDir, "truth", "ack.tsv")
	if raw, err := os.ReadFile(ackPath); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			cols := strings.SplitN(line, "\t", 6)
			if len(cols) < 5 {
				continue
			}
			summary := ""
			if len(cols) == 6 {
				summary = cols[5]
			}
			// Sanitize host-specific path prefix to portable basename so snapshots never leak OS paths!
			portableName := filepath.Base(strings.ReplaceAll(cols[3], "\\", "/"))
			entry := WorkspaceAckEntry{
				Timestamp: cols[0],
				Actor:     cols[1],
				State:     cols[2],
				Artifact:  portableName,
				SHA8:      cols[4],
				Summary:   summary,
			}
			snap.AckCount++
			snap.ActorCounts[entry.Actor]++
			snap.StateCounts[entry.State]++
			h.Write([]byte(entry.Timestamp + "|" + entry.Actor + "|" + entry.State + "|" + entry.Artifact + "|" + entry.SHA8 + "\n"))
			snap.RecentAcks = append(snap.RecentAcks, entry)
			if len(snap.RecentAcks) > 8 {
				snap.RecentAcks = snap.RecentAcks[len(snap.RecentAcks)-8:]
			}
		}
	} else if !os.IsNotExist(err) {
		return snap, err
	}

	sparkPath := filepath.Join(b.RootDir, "truth", "sparks.jsonl")
	if raw, err := os.ReadFile(sparkPath); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.TrimSpace(line) != "" {
				snap.SparkCount++
				h.Write([]byte("spark|" + line + "\n"))
			}
		}
	}
	snap.LedgerRootHex = hex.EncodeToString(h.Sum(nil))
	return snap, nil
}

// ExportPortableTruthCapsule packages the sanitized workspace truth summary into a universal
// .xyz v2.0 self-verifying file portable across macOS, Linux, Windows, and WebAssembly.
func (b *LocalFSWorkspaceBridge) ExportPortableTruthCapsule(outXYZPath string) (PortableCapsule, error) {
	snap, err := b.InspectLiveWorkspace()
	if err != nil {
		return PortableCapsule{}, err
	}
	snapJSON, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return PortableCapsule{}, err
	}
	store := NewContentBlobStore()
	layer := NewBaseCoWLayer("workspace-truth", store)
	layer.Author = "xyz-workspace-bridge"
	layer.Write("truth/workspace_snapshot.json", snapJSON)
	return ExportCoWToCapsule(outXYZPath, []*CoWLayer{layer}, store)
}

// MountSummary describes one read-only external local data directory attached at runtime
// (strictly separated from universal source code — zero host paths hardcoded in code!).
type MountSummary struct {
	Label      string `json:"label"`
	Exists     bool   `json:"exists"`
	EntryCount int    `json:"entry_count"`
	KeyFiles   int    `json:"key_files"`
}

// InspectExternalMounts inspects any set of runtime-supplied host directories read-only
// (e.g. truth ledger, receipts store, local archive) without mutating or mixing them with source code.
func InspectExternalMounts(mounts map[string]string) []MountSummary {
	var out []MountSummary
	for label, dir := range mounts {
		ms := MountSummary{Label: label}
		if strings.TrimSpace(dir) == "" {
			out = append(out, ms)
			continue
		}
		entries, err := os.ReadDir(filepath.Clean(dir))
		if err != nil {
			out = append(out, ms)
			continue
		}
		ms.Exists = true
		ms.EntryCount = len(entries)
		for _, e := range entries {
			name := strings.ToLower(e.Name())
			if strings.HasSuffix(name, ".tsv") || strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".xyz") {
				ms.KeyFiles++
			}
		}
		out = append(out, ms)
	}
	return out
}

package kernel

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnpackSymlink: a component of the unpack target path (below destDir) is a symbolic link.
// Writing through it could land outside destDir, so the unpack refuses.
var ErrUnpackSymlink = errors.New("ERR_UNPACK_SYMLINK")

// ErrUnpackExists: the target file already exists and overwrite was not requested.
var ErrUnpackExists = errors.New("ERR_UNPACK_EXISTS")

// UnpackCapsuleBranch safely materializes a verified branch into destDir with Zip-Slip containment.
// It never replaces an existing file; see UnpackCapsuleBranchOpts for --overwrite.
func UnpackCapsuleBranch(inPath, branchName, destDir string) (int, error) {
	return UnpackCapsuleBranchOpts(inPath, branchName, destDir, false)
}

// unpackCheck walks every component of rel below absDest with Lstat. It returns the first
// symbolic link (ErrUnpackSymlink) or non-directory parent it meets, and reports whether the
// final file already exists. It never follows a link and never creates anything.
func unpackCheck(absDest, rel string) (exists bool, err error) {
	parts := strings.Split(rel, "/")
	cur := absDest
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil // nothing deeper can exist either
		}
		if err != nil {
			return false, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return false, fmt.Errorf("%w:%s", ErrUnpackSymlink, rel)
		}
		last := i == len(parts)-1
		if last && !info.Mode().IsRegular() {
			return true, fmt.Errorf("ERR_UNPACK_NOT_REGULAR:%s", rel)
		}
		if !last && !info.IsDir() {
			return false, fmt.Errorf("ERR_UNPACK_PARENT_NOT_DIR:%s", rel)
		}
		if last {
			return true, nil
		}
	}
	return false, nil
}

// UnpackCapsuleBranchOpts is UnpackCapsuleBranch with an explicit overwrite switch.
// Every directory level below destDir is checked with Lstat (a link at any level fails with
// ErrUnpackSymlink); directories are made 0700 one level at a time, files are created
// O_CREATE|O_EXCL|O_WRONLY with mode 0600. With overwrite, an existing regular file is replaced
// by renaming a fresh 0600 temp file over it (a link is still refused, never followed).
// destDir itself is resolved once (the caller chose it); only paths below it are checked.
// Residual: a directory swapped for a link between the check and the write by another process
// is not caught (os.Root, Go 1.24, would close it; go.mod stays at 1.22).
func UnpackCapsuleBranchOpts(inPath, branchName, destDir string, overwrite bool) (int, error) {
	_, _, layers, err := ImportAndVerifyCapsule(inPath)
	if err != nil {
		return 0, err
	}
	target, ok := layers[branchName]
	if !ok {
		return 0, fmt.Errorf("ERR_XYZ_BRANCH_NOT_FOUND:%s", branchName)
	}
	effective := effectiveBranchFiles(target)
	absDest, err := unpackRoot(destDir)
	if err != nil {
		return 0, err
	}
	// Pass 1 (read-only): refuse before writing anything.
	rels := make(map[string]string, len(effective))
	for rel, h := range effective {
		cleanRel, err := unpackPlan(absDest, rel, overwrite)
		if err != nil {
			return 0, err
		}
		if _, found := target.Store.Get(h); !found {
			return 0, fmt.Errorf("ERR_XYZ_MISSING_BLOB:%s", h)
		}
		rels[rel] = cleanRel
	}
	// Pass 2: write, re-checking each path right before it is touched.
	written := 0
	for rel, h := range effective {
		data, _ := target.Store.Get(h)
		if err := unpackOne(absDest, rels[rel], data, overwrite); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

// effectiveBranchFiles folds a layer chain into path -> blob hash (overlays applied, whiteouts removed).
func effectiveBranchFiles(target *CoWLayer) map[string]string {
	var chain []*CoWLayer
	for cur := target; cur != nil; cur = cur.Parent {
		chain = append(chain, cur)
	}
	effective := make(map[string]string)
	for i := len(chain) - 1; i >= 0; i-- {
		for p, h := range chain[i].overlay {
			effective[p] = h
		}
		for wp := range chain[i].whiteouts {
			delete(effective, wp)
		}
	}
	return effective
}

// unpackRoot creates destDir (0700) and resolves it once; the caller chose it, so a link
// above or at destDir is allowed. Everything below it is checked per path.
func unpackRoot(destDir string) (string, error) {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return "", err
	}
	if err := MkdirPrivate(absDest); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absDest)
}

// unpackPlan validates one capsule path: sanitized, inside absDest, no link on the way,
// and no existing file unless overwrite. It returns the cleaned slash path.
func unpackPlan(absDest, rel string, overwrite bool) (string, error) {
	cleanRel, err := SanitizeCapsulePath(rel)
	if err != nil {
		return "", err
	}
	fullPath := filepath.Join(absDest, filepath.FromSlash(cleanRel))
	checkRel, err := filepath.Rel(absDest, fullPath)
	if err != nil || strings.HasPrefix(checkRel, "..") {
		return "", fmt.Errorf("ERR_ZIP_SLIP_BLOCKED:%s", rel)
	}
	exists, err := unpackCheck(absDest, cleanRel)
	if err != nil {
		return "", err
	}
	if exists && !overwrite {
		return "", fmt.Errorf("%w:%s", ErrUnpackExists, rel)
	}
	return cleanRel, nil
}

// unpackOne re-checks cleanRel, makes its parent directories (0700, one level at a time,
// never through a link) and writes the file.
func unpackOne(absDest, cleanRel string, data []byte, overwrite bool) error {
	exists, err := unpackCheck(absDest, cleanRel)
	if err != nil {
		return err
	}
	if exists && !overwrite {
		return fmt.Errorf("%w:%s", ErrUnpackExists, cleanRel)
	}
	dir := absDest
	parts := strings.Split(cleanRel, "/")
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			securePrivate(dir, true) // WINACL
		} else if err != nil {
			return err
		}
	}
	return writeUnpackFile(filepath.Join(dir, parts[len(parts)-1]), data, exists)
}

// writeUnpackFile creates path owner-only. Fresh files use O_EXCL (which also refuses a link
// planted at path); replacing goes through a fresh O_EXCL temp file renamed over path.
func writeUnpackFile(path string, data []byte, replace bool) error {
	dst := path
	if replace {
		dst = fmt.Sprintf("%s.unpack-%d.tmp", path, os.Getpid())
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) && !replace {
			return fmt.Errorf("%w:%s", ErrUnpackExists, path)
		}
		return err
	}
	SecurePrivateFile(dst) // WINACL：写入内容前先收紧
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if replace {
		return os.Rename(dst, path)
	}
	return nil
}

// BranchCapsuleFile forks a new zero-copy agent branch inside an existing .xyz file on disk.
// Each path in forget is whited out (CoWLayer.DeleteWhiteout) in the NEW branch only: the parent
// keeps the file, the new branch reads and unpacks as if it never existed. The capsule format
// already carries whiteouts, so nothing in the on-disk layout changes.
func BranchCapsuleFile(xyzPath, parentBranch, newBranch, author string, forget ...string) (PortableCapsule, error) {
	_, store, layers, err := ImportAndVerifyCapsule(xyzPath)
	if err != nil {
		return PortableCapsule{}, err
	}
	parent, ok := layers[parentBranch]
	if !ok {
		return PortableCapsule{}, fmt.Errorf("ERR_PARENT_BRANCH_NOT_FOUND:%s", parentBranch)
	}
	if _, exists := layers[newBranch]; exists {
		return PortableCapsule{}, fmt.Errorf("ERR_BRANCH_EXISTS:%s", newBranch)
	}
	child := parent.ForkZeroCopy(newBranch, author)
	for _, p := range forget {
		child.DeleteWhiteout(p)
	}
	layers[newBranch] = child
	all := make([]*CoWLayer, 0, len(layers))
	for _, l := range layers {
		all = append(all, l)
	}
	return ExportCoWToCapsule(xyzPath, all, store)
}

// MergeCapsuleFile merges two parallel agent branches inside a .xyz file into baseBranch.
func MergeCapsuleFile(xyzPath, baseBranch, branchA, branchB, verifier string) (MergeResult, PortableCapsule, error) {
	_, store, layers, err := ImportAndVerifyCapsule(xyzPath)
	if err != nil {
		return MergeResult{}, PortableCapsule{}, err
	}
	base, ok0 := layers[baseBranch]
	la, ok1 := layers[branchA]
	lb, ok2 := layers[branchB]
	if !ok0 || !ok1 || !ok2 {
		return MergeResult{}, PortableCapsule{}, fmt.Errorf("ERR_BRANCH_NOT_FOUND")
	}
	res := MergeParallelBranches(base, la, lb, verifier)
	if !res.Merged {
		return res, PortableCapsule{}, fmt.Errorf("%s", res.RejectReason)
	}
	all := make([]*CoWLayer, 0, len(layers))
	for _, l := range layers {
		all = append(all, l)
	}
	capObj, err := ExportCoWToCapsule(xyzPath, all, store)
	return res, capObj, err
}

// PackDirectoryToCapsuleReport is PackDirectoryToCapsule plus the list of index entries it
// refused to pack (symbolic links and submodules), formatted "path (symlink)".
func PackDirectoryToCapsuleReport(srcDir, outPath, branchName, author string) (PortableCapsule, []string, error) {
	store := NewContentBlobStore()
	base := NewBaseCoWLayer(branchName, store)
	base.Author = author
	skipped, err := packIndex(srcDir, base)
	if err != nil {
		return PortableCapsule{}, nil, err
	}
	capObj, err := ExportCoWToCapsule(outPath, []*CoWLayer{base}, store)
	return capObj, skipped, err
}

// WireMerkleSyncClient exchanges compact binary frames over ANY real net.Conn.
func WireMerkleSyncClient(conn net.Conn, local *FastMerkleTrie) (int, int, error) {
	root := local.Commit()
	if _, err := conn.Write(root[:]); err != nil {
		return 0, 0, err
	}
	wireBytes := 32
	var status [1]byte
	if _, err := io.ReadFull(conn, status[:]); err != nil {
		return 0, wireBytes, err
	}
	wireBytes++
	if status[0] == 0 {
		return 0, wireBytes, nil
	}
	for i := 0; i < 16; i++ {
		if _, err := conn.Write(local.l1Hash[i][:]); err != nil {
			return 0, wireBytes, err
		}
	}
	wireBytes += 16 * 32
	var cntBuf [4]byte
	if _, err := io.ReadFull(conn, cntBuf[:]); err != nil {
		return 0, wireBytes, err
	}
	wireBytes += 4
	nDeltas := int(binary.LittleEndian.Uint32(cntBuf[:]))
	for i := 0; i < nDeltas; i++ {
		var lens [8]byte
		if _, err := io.ReadFull(conn, lens[:]); err != nil {
			return i, wireBytes, err
		}
		kLen := binary.LittleEndian.Uint32(lens[0:4])
		vLen := binary.LittleEndian.Uint32(lens[4:8])
		kBuf := make([]byte, kLen)
		vBuf := make([]byte, vLen)
		if _, err := io.ReadFull(conn, kBuf); err != nil {
			return i, wireBytes, err
		}
		if _, err := io.ReadFull(conn, vBuf); err != nil {
			return i, wireBytes, err
		}
		wireBytes += 8 + int(kLen) + int(vLen)
		local.Put(string(kBuf), vBuf)
	}
	local.Commit()
	return nDeltas, wireBytes, nil
}

// WireMerkleSyncServer serves delta records over any net.Conn to a connecting peer.
func WireMerkleSyncServer(conn net.Conn, local *FastMerkleTrie) error {
	local.Commit()
	var peerRoot [32]byte
	if _, err := io.ReadFull(conn, peerRoot[:]); err != nil {
		return err
	}
	if peerRoot == local.root {
		_, err := conn.Write([]byte{0})
		return err
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}
	var peerL1 [16][32]byte
	for i := 0; i < 16; i++ {
		if _, err := io.ReadFull(conn, peerL1[i][:]); err != nil {
			return err
		}
	}
	type kv struct {
		k string
		v []byte
	}
	var deltas []kv
	for i := 0; i < 16; i++ {
		if peerL1[i] == local.l1Hash[i] {
			continue
		}
		startB := i << 8
		endB := startB + 256
		for b := startB; b < endB; b++ {
			for _, k := range local.buckets[b] {
				deltas = append(deltas, kv{k: k, v: local.items[k]})
			}
		}
	}
	var cntBuf [4]byte
	binary.LittleEndian.PutUint32(cntBuf[:], uint32(len(deltas)))
	if _, err := conn.Write(cntBuf[:]); err != nil {
		return err
	}
	for _, d := range deltas {
		var lens [8]byte
		binary.LittleEndian.PutUint32(lens[0:4], uint32(len(d.k)))
		binary.LittleEndian.PutUint32(lens[4:8], uint32(len(d.v)))
		if _, err := conn.Write(lens[:]); err != nil {
			return err
		}
		if _, err := conn.Write([]byte(d.k)); err != nil {
			return err
		}
		if _, err := conn.Write(d.v); err != nil {
			return err
		}
	}
	return nil
}

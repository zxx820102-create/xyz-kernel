package kernel

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Use the repository at dir even when the caller is itself running in a Git hook.
func capsuleGit(dir string, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Stdin = dir, stdin
	for _, v := range cmd.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("pack requires a Git worktree: git %s: %w", args[0], err)
	}
	return out, nil
}

func excludedPackPath(path, hooks string) bool {
	path = strings.ToLower(path)
	if hooks == "." || strings.HasPrefix(path+"/", hooks+"/") {
		return true
	}
	for _, part := range strings.Split(path, "/") {
		switch part {
		case ".git", ".hg", ".svn", "hooks", ".githooks", ".git-hooks", "bin":
			return true
		}
	}
	return strings.HasSuffix(path, ".xyz") || strings.HasSuffix(path, ".xyzc")
}

type packEntry struct{ path, oid string }

// Symbolic links and submodules are never packed; they come back in skipped as "path (symlink)".
func indexedPackFiles(dir string) (files []packEntry, skipped []string, err error) {
	// Check exclusions relative to the repository, even for "pack bin" or a subdirectory.
	meta, err := capsuleGit(dir, nil, "rev-parse", "--show-toplevel", "--show-prefix", "--path-format=absolute", "--git-path", "hooks")
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(meta), "\n"), "\n")
	if len(lines) != 3 || !filepath.IsAbs(lines[2]) {
		return nil, nil, fmt.Errorf("invalid Git worktree or hooks path")
	}
	hooks, err := filepath.Rel(lines[0], lines[2])
	if err != nil {
		return nil, nil, err
	}
	hooks = strings.ToLower(filepath.ToSlash(hooks))
	raw, err := capsuleGit(dir, nil, "ls-files", "--stage", "-z", "--", ".")
	if err != nil {
		return nil, nil, err
	}
	for _, record := range strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00") {
		if record == "" {
			continue
		}
		header, path, ok := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || fields[2] != "0" {
			return nil, nil, fmt.Errorf("invalid or unmerged Git index entry: %q", path)
		}
		if fields[0] != "100644" && fields[0] != "100755" {
			kind := "special"
			switch fields[0] {
			case "120000":
				kind = "symlink"
			case "160000":
				kind = "submodule"
			}
			skipped = append(skipped, path+" ("+kind+")")
			continue // no symbolic links or submodules
		}
		if !excludedPackPath(lines[1]+path, hooks) {
			files = append(files, packEntry{path, fields[1]})
		}
	}
	return files, skipped, nil
}

// Read the indexed objects, never filesystem paths. A link swapped in after
// staging (including a parent directory) cannot change the bytes we export.
func packIndex(dir string, base *CoWLayer) ([]string, error) {
	files, skipped, err := indexedPackFiles(dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("srcDir 下没有被跟踪的文件")
	}
	var ids strings.Builder
	for _, file := range files {
		ids.WriteString(file.oid + "\n")
	}
	raw, err := capsuleGit(dir, strings.NewReader(ids.String()), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		header, data, ok := bytes.Cut(raw, []byte{'\n'})
		size, blob := strings.CutPrefix(string(header), file.oid+" blob ")
		n, err := strconv.Atoi(size)
		if !ok || !blob || err != nil || n < 0 || n >= len(data) || data[n] != '\n' {
			return nil, fmt.Errorf("invalid or missing Git blob for %q", file.path)
		}
		base.Write(file.path, data[:n])
		raw = data[n+1:]
	}
	return skipped, nil
}

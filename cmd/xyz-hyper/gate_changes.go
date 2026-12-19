package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type gateLine struct {
	file string
	line int
	text string
}

type gateChanges struct {
	base           string
	added, removed []gateLine
}

func gateGit(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gate: git %s: %w", args[0], err)
	}
	return out, nil
}

// Use the entire branch plus the current worktree. HEAD^ would miss an
// earlier commit, and HEAD alone misses the changes in a pre-commit hook.
func gateBase(root string) (string, error) {
	refs, err := gateGit(root, "for-each-ref", "--format=%(refname)", "refs/remotes/origin/main", "refs/heads/main")
	if err != nil {
		return "", err
	}
	for _, ref := range []string{"refs/remotes/origin/main", "refs/heads/main"} {
		if !bytes.Contains(refs, []byte(ref+"\n")) {
			continue
		}
		base, err := gateGit(root, "merge-base", "HEAD", ref)
		if err != nil {
			return "", fmt.Errorf("cannot find a common base with %s, fetch main with history: %w", ref, err)
		}
		return strings.TrimSpace(string(base)), nil
	}
	return "", fmt.Errorf("gate requires origin/main or local main, fetch main with history")
}

// Distinguish files absent at the base from failures to read repository data.
func gateFileAt(root, ref, path string) ([]byte, error) {
	if ref == "" {
		return nil, nil
	}
	names, err := gateGit(root, "ls-tree", "--name-only", ref, "--", path)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	return gateGit(root, "show", ref+":"+path)
}

func changedGateLines(root string) (gateChanges, error) {
	var changes gateChanges
	if _, err := os.Lstat(filepath.Join(root, ".git")); os.IsNotExist(err) {
		// Source trees without Git metadata have no trusted history.
		err = changes.scanTree(root)
		return changes, err
	}
	base, err := gateBase(root)
	if err != nil {
		return changes, err
	}
	changes.base = base
	diff, err := gateGit(root, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=0", "--ignore-cr-at-eol", base, "--")
	if err != nil {
		return changes, err
	}
	if err = changes.readPatch(diff); err != nil {
		return changes, err
	}
	files, err := gateGit(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return changes, err
	}
	for _, path := range bytes.Split(files, []byte{0}) {
		if len(path) == 0 {
			continue
		}
		if err := changes.scanNew(root, string(path)); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

func (g *gateChanges) scanTree(root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "bin" || d.Name() == "node_modules" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		return g.scanNew(root, filepath.ToSlash(rel))
	})
}

func (g *gateChanges) scanNew(root, file string) error {
	path := filepath.Join(root, filepath.FromSlash(file))
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.IndexByte(data, 0) >= 0 {
		return err
	}
	for i, line := range strings.Split(string(data), "\n") {
		g.added = append(g.added, gateLine{file, i + 1, strings.TrimSuffix(line, "\r")})
	}
	return nil
}

var gateHunk = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,[0-9]+)? @@`)

func gatePatchName(name string) (string, error) {
	name = strings.TrimSuffix(name, "\t")
	if strings.HasPrefix(name, `"`) {
		s, err := strconv.Unquote(name)
		if err != nil {
			return "", err
		}
		name = s
	}
	if name == "/dev/null" {
		return "", nil
	}
	if !strings.HasPrefix(name, "b/") {
		return "", fmt.Errorf("unexpected Git diff path %q", name)
	}
	return name[2:], nil
}

// Only treat +++ as metadata before the first hunk. A new line of text
// beginning with two plus signs has exactly that prefix in a patch.
func (g *gateChanges) readPatch(diff []byte) error {
	var file string
	var n int
	for _, line := range strings.Split(string(diff), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, n = "", 0
		case n == 0 && strings.HasPrefix(line, "+++ "):
			path, err := gatePatchName(line[4:])
			if err != nil {
				return err
			}
			file = path
		case strings.HasPrefix(line, "@@ "):
			m := gateHunk.FindStringSubmatch(line)
			if m == nil {
				return fmt.Errorf("invalid Git hunk: %q", line)
			}
			start, err := strconv.Atoi(m[1])
			if err != nil {
				return err
			}
			n = start
		case file != "" && strings.HasPrefix(line, "+"):
			g.added = append(g.added, gateLine{file, n, strings.TrimSuffix(line[1:], "\r")})
			n++
		case file != "" && strings.HasPrefix(line, "-"):
			g.removed = append(g.removed, gateLine{file, 0, strings.TrimSuffix(line[1:], "\r")})
		case strings.HasPrefix(line, " "):
			n++
		}
	}
	return nil
}

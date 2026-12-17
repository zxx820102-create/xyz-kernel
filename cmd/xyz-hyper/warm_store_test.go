package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func TestWarmCommunityCorrupt(t *testing.T) {
	for _, name := range []string{"bounties.json", "guild_tasks.json"} {
		for _, raw := range []string{"{", "null"} {
			t.Run(name+"/"+raw, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
					t.Fatal(err)
				}
				if h, err := newWarmHumanAppHandler(dir); h != nil || !errors.Is(err, core.ErrStateCorrupt) {
					t.Fatalf("expected corrupt state, got %v", err)
				}
				files, err := filepath.Glob(path + ".corrupt-*")
				if err != nil || len(files) != 1 {
					t.Fatalf("quarantine: %v %v", files, err)
				}
				if b, err := os.ReadFile(files[0]); err != nil || string(b) != raw {
					t.Fatalf("quarantined bytes changed: %v", err)
				}
				for _, p := range []string{path, filepath.Join(dir, "care_node_state.json")} {
					if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("unexpected seed or original file %s: %v", p, err)
					}
				}
			})
		}
	}
}

func TestCorruptStartupCLI(t *testing.T) {
	if command := os.Getenv("XYZ_TEST_CORRUPT_CLI"); command != "" {
		os.Args = []string{"xyz-hyper", command, "127.0.0.1:0"}
		main()
		t.Fatal("startup returned")
	}
	for _, tc := range []struct{ command, name, message string }{
		{"app", "care_node_state.json", "状态文件损坏"},
		{"app", "node_identity.key", "身份文件损坏，请从备份恢复"},
		{"app", "bounties.json", "状态文件损坏"},
		{"app", "guild_tasks.json", "状态文件损坏"},
		{"heal", "healing.key", "身份文件损坏，请从备份恢复"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, ".xyz", "heal")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, tc.name), []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCorruptStartupCLI$")
			cmd.Env = append(os.Environ(), "XYZ_TEST_CORRUPT_CLI="+tc.command,
				"HOME="+home, "USERPROFILE="+home, "XYZ_CARE_DATA_DIR="+dir, "XYZ_APP_TOKEN=")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(out) != 0 ||
				strings.Count(stderr.String(), "\n") != 1 || !strings.Contains(stderr.String(), tc.message) {
				t.Fatalf("expected exit 1 and one recovery message, got %v, stderr=%q", err, stderr.String())
			}
		})
	}
}

package atom

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestLogConcurrentNoDupNoFork(t *testing.T) {
	for _, kind := range []string{"duplicate", "supersede"} {
		for round := 0; round < 10; round++ {
			p := filepath.Join(t.TempDir(), "r.jsonl")
			a := ceFact()
			a.To = strings.Repeat("x", 30000)
			if err := OpenLog(p).Append(a); err != nil {
				t.Fatal(err)
			}
			start := make(chan struct{})
			var wg sync.WaitGroup
			var mu sync.Mutex
			okN := 0
			for k := 0; k < 8; k++ {
				wg.Add(1)
				go func(k int) {
					defer wg.Done()
					b := ceFact()
					b.ID = "dup"
					if kind == "supersede" {
						b.ID, b.Supersedes = fmt.Sprintf("nr%d", k), a.ID
					}
					<-start
					if OpenLog(p).AppendAs(b, "alice") == nil {
						mu.Lock()
						okN++
						mu.Unlock()
					}
				}(k)
			}
			close(start)
			wg.Wait()
			all, err := OpenLog(p).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 2 || okN != 1 {
				t.Fatalf("%s round %d: %d records, %d successes (want 2 and 1)", kind, round, len(all), okN)
			}
		}
	}
}

func TestLogCrossProcessAppend(t *testing.T) {
	if p := os.Getenv("ATOM_LOG_CHILD"); p != "" {
		l, k := OpenLog(p), os.Getenv("ATOM_LOG_K")
		for i := 0; i < 15; i++ {
			a := ceFact()
			a.ID = fmt.Sprintf("c%s-%d", k, i)
			if err := l.Append(a); err != nil {
				fmt.Println("child append:", err)
				os.Exit(3)
			}
		}
		d, s := ceFact(), ceFact()
		d.ID = "dup"
		s.ID, s.Supersedes = "sup"+k, "p"
		_ = l.Append(d)
		_ = l.AppendAs(s, "alice")
		os.Exit(0)
	}
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("no subprocesses")
	}
	p := filepath.Join(t.TempDir(), "x.jsonl")
	if err := OpenLog(p).Append(ceFact()); err != nil {
		t.Fatal(err)
	}
	var cmds []*exec.Cmd
	for k := 0; k < 4; k++ {
		c := exec.Command(os.Args[0], "-test.run=^TestLogCrossProcessAppend$")
		c.Env = append(os.Environ(), "ATOM_LOG_CHILD="+p, fmt.Sprintf("ATOM_LOG_K=%d", k))
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, c)
	}
	for _, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("child: %v", err)
		}
	}
	all, st, err := OpenLog(p).ReadAllWithStats()
	if err != nil || st != (ReadStats{}) {
		t.Fatalf("read: %v stats=%+v", err, st)
	}
	dups, sups := 0, 0
	for _, a := range all {
		if a.ID == "dup" {
			dups++
		}
		if a.Supersedes == "p" {
			sups++
		}
	}
	if len(all) != 1+4*15+2 || dups != 1 || sups != 1 {
		t.Fatalf("records=%d dup=%d supersede=%d (want 63, 1, 1)", len(all), dups, sups)
	}
}

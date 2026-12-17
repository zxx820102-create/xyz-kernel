//go:build acceptbench

package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// scripts/accept.py feeds only timestamps. All requests are complete HTTP
// transactions over in-memory pipes. There is no address or TCP transport.
type replayListener struct {
	pending chan net.Conn
	stop    chan struct{}
	once    sync.Once
}

func (l *replayListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.pending:
		return c, nil
	case <-l.stop:
		return nil, net.ErrClosed
	}
}
func (l *replayListener) Addr() net.Addr { return &net.TCPAddr{} }
func (l *replayListener) Close() error   { l.once.Do(func() { close(l.stop) }); return nil }

func (l *replayListener) get(due time.Time, probe bool) bool {
	client, server := net.Pipe()
	defer client.Close()
	deadline := due.Add(3 * time.Second)
	client.SetDeadline(deadline)
	select {
	case l.pending <- server:
	default:
		server.Close()
		return false
	}
	path := "/manifest.json"
	if probe {
		path = "/"
	}
	if _, err := io.WriteString(client, "GET "+path+" HTTP/1.1\r\nHost: fixture\r\nX-XYZ-Token: fixture\r\n\r\n"); err != nil {
		return false
	}
	resp, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		return false
	}
	resp.Body.Close()
	ok := resp.StatusCode == 200 && time.Now().Before(deadline)
	if !probe && ok {
		// Hold only completed keep-alives, long enough to fill either limit.
		client.SetReadDeadline(time.Now().Add(2 * time.Second))
		var b [1]byte
		client.Read(b[:])
	}
	return ok
}

func TestAcceptReplay(t *testing.T) {
	n, err := strconv.Atoi(os.Getenv("ACCEPT_CAP"))
	if err != nil || (n != 0 && n != 1024 && n != 4096) {
		t.Fatal("run via scripts/accept.py")
	}
	l := &replayListener{pending: make(chan net.Conn, 512), stop: make(chan struct{})}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)
	})
	srv, ln := newGuardedServer(l, "", h, "fixture", n)
	finished := make(chan error, 1)
	go func() { finished <- srv.Serve(ln) }()
	defer srv.Close()
	var wg sync.WaitGroup
	var success, probes atomic.Int64
	var lag []time.Duration
	count := 0
	in := bufio.NewReader(os.Stdin)
	for {
		var row [9]byte
		if _, err := io.ReadFull(in, row[:]); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		due := time.Unix(0, int64(binary.LittleEndian.Uint64(row[:8])))
		probe := row[8] == 1
		if probe {
			count++
		} else {
			lag = append(lag, time.Since(due))
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.get(due, probe) {
				if probe {
					probes.Add(1)
				} else {
					success.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	srv.Close()
	if err := <-finished; err != http.ErrServerClosed {
		t.Fatal(err)
	}
	if len(lag) != 75000 || count != 40 {
		t.Fatalf("incomplete input: %d + %d", len(lag), count)
	}
	sort.Slice(lag, func(i, j int) bool { return lag[i] < lag[j] })
	p99 := lag[len(lag)*99/100]
	t.Logf("cap=%d HTTP200=%d/75000 probes=%d/40 input_p99=%s input_max=%s", n, success.Load(), probes.Load(), p99, lag[len(lag)-1])
	if p99 > 20*time.Millisecond || lag[len(lag)-1] > 250*time.Millisecond {
		t.Error("invalid run: producer or replay backlog")
	}
	if success.Load() != 75000 || probes.Load() != 40 {
		t.Error("incomplete HTTP responses")
	}
}

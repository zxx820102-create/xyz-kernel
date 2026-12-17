package main

import (
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"
)

// Exercise the actual admission and release paths without sockets or OS limits.
type benchListener struct{ net.Listener }
type benchConn struct{ net.Conn }

func (benchListener) Accept() (net.Conn, error) { return benchConn{}, nil }
func (benchConn) Close() error                  { return nil }

func fullListener(t testing.TB, n int) (*limitListener, []net.Conn) {
	t.Helper()
	l := newLimitListener(benchListener{}, n).(*limitListener)
	pool := make([]net.Conn, n)
	for i := range pool {
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		pool[i] = c
	}
	return l, pool
}

func BenchmarkGuardPick(b *testing.B) {
	for _, n := range []int{128, 1024, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			l, cs := fullListener(b, n)
			now := time.Now()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if l.pickVictim(now) != nil {
					b.Fatal("unexpected eviction")
				}
			}
			_ = cs
		})
	}
}

func BenchmarkGuardAccept(b *testing.B) {
	for _, n := range []int{128, 1024, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			l, cs := fullListener(b, n)
			for _, c := range cs {
				l.connState(c, http.StateIdle)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				c, err := l.Accept()
				if err != nil {
					b.Fatal(err)
				}
				l.connState(c, http.StateIdle)
			}
		})
	}
}

// Keep a quarter of the slots transitioning in parallel with admission.
func BenchmarkGuardCallbacks(b *testing.B) {
	l, cs := fullListener(b, 4096)
	for _, c := range cs[:3072] {
		l.connState(c, http.StateIdle)
	}
	stop := make(chan struct{})
	done := make(chan struct{}, 4)
	for i := 0; i < 4; i++ {
		pool := cs[3072+i*256 : 3072+(i+1)*256]
		go func() {
			defer func() { done <- struct{}{} }()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				c := pool[i%len(pool)]
				l.connState(c, http.StateActive)
				l.setPhase(c.(*limitConn), phaseBusy)
			}
		}()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := l.Accept()
		if err != nil {
			b.Fatal(err)
		}
		l.connState(c, http.StateIdle)
	}
	b.StopTimer()
	close(stop)
	for i := 0; i < 4; i++ {
		<-done
	}
}

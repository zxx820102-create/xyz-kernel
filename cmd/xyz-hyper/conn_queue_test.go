package main

import (
	"math/rand"
	"net/http"
	"testing"
	"time"
)

func TestQueueFollowsPhaseEntry(t *testing.T) {
	l, cs := fullListener(t, 4)
	a, b, c, d := cs[0], cs[1], cs[2], cs[3]
	// Enter idle out of accept order, remove the middle, then renew the head.
	for _, conn := range []int{2, 0, 1} {
		l.connState(cs[conn], http.StateIdle)
	}
	l.setPhase(a.(*limitConn), phaseBusy)
	l.connState(c, http.StateIdle)
	if got := l.pickVictim(time.Now()); got != b {
		t.Fatal("idle age must follow the latest callback")
	}
	l.connState(b, http.StateIdle)
	l.connState(d, http.StateHijacked)
	l.connState(d, http.StateActive)
	if got := l.pickVictim(time.Now()); got != c {
		t.Fatal("wrong second victim")
	}
	if l.pickVictim(time.Now().Add(time.Hour)) != nil {
		t.Fatal("busy or detached connection returned")
	}
	for _, conn := range cs {
		conn.Close()
		conn.Close()
	}
	if len(l.sem) != 0 || l.idle != (connQueue{}) || l.waiting != (connQueue{}) {
		t.Fatal("slot or queue leak")
	}
}

func TestQueueProtectsNewWait(t *testing.T) {
	l, cs := fullListener(t, 2)
	l.connState(cs[0], http.StateActive)
	first := cs[1].(*limitConn)
	edge := first.since.Add(evictMinWait)
	if l.pickVictim(edge.Add(-time.Nanosecond)) != nil {
		t.Fatal("early eviction")
	}
	if l.pickVictim(edge) != first {
		t.Fatal("oldest eligible waiter skipped")
	}
}

// Independent linear model: registration order breaks equal-clock ties.
func TestQueueMatchesScan(t *testing.T) {
	l, cs := fullListener(t, 64)
	live := map[*limitConn]int{}
	for i, c := range cs {
		live[c.(*limitConn)] = i
	}
	rng := rand.New(rand.NewSource(15))
	for step := len(cs); step < 10000; step++ {
		i := rng.Intn(len(cs))
		c := cs[i].(*limitConn)
		switch rng.Intn(6) {
		case 0, 1, 2:
			l.setPhase(c, []connPhase{phaseBusy, phaseIdle, phaseWaiting}[rng.Intn(3)])
			live[c] = step
			continue
		case 3:
			c.forget()
		default:
			now := time.Now().Add(time.Duration(rng.Intn(2)) * evictMinWait)
			var want *limitConn
			for x, order := range live {
				if x.phase == phaseBusy || (x.phase == phaseWaiting && now.Sub(x.since) < evictMinWait) {
					continue
				}
				if want == nil || x.phase == phaseIdle && want.phase != phaseIdle || x.phase == want.phase && order < live[want] {
					want = x
				}
			}
			if got := l.pickVictim(now); got != want {
				t.Fatalf("step %d: got %p want %p", step, got, want)
			}
			if want == nil {
				continue
			}
			c = want
			for j, x := range cs {
				if x == c {
					i = j
					break
				}
			}
		}
		delete(live, c)
		l.connState(c, http.StateIdle)
		if c.phase != phaseDetached || c.prev != nil || c.next != nil {
			t.Fatalf("step %d: stale membership", step)
		}
		c.Close()
		next, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		cs[i] = next
		live[next.(*limitConn)] = step
	}
}

package main

import (
	"net"
	"sync"
	"time"
)

type connPhase int

const (
	phaseDetached connPhase = iota // 尚未登记，或已摘掉，迟到的回调不能重新入队
	phaseWaiting                   // 刚连上或正在收请求头，还没进处理函数
	phaseIdle                      // 一个请求处理完，keep-alive 空闲着
	phaseBusy                      // 正在处理函数里
)

type limitConn struct {
	net.Conn
	once sync.Once
	l    *limitListener
	// 以下由 l.mu 保护
	phase      connPhase
	since      time.Time
	prev, next *limitConn
}

// 两条队列共用连接自身的指针。每次换阶段都在 l.mu 内取时间、移到队尾，
// 所以队首的 since 最早。busy 和 detached 不占队列位置。
type connQueue struct {
	head, tail *limitConn
}

func (l *limitListener) queue(p connPhase) *connQueue {
	switch p {
	case phaseIdle:
		return &l.idle
	case phaseWaiting:
		return &l.waiting
	}
	return nil
}

// 调用方持有 l.mu。Close、ConnState 和挑人都可能摘同一条连接。
func (l *limitListener) detach(c *limitConn) {
	if q := l.queue(c.phase); q != nil {
		if c.prev == nil {
			q.head = c.next
		} else {
			c.prev.next = c.next
		}
		if c.next == nil {
			q.tail = c.prev
		} else {
			c.next.prev = c.prev
		}
		c.prev, c.next = nil, nil
	}
	c.phase = phaseDetached
}

// 调用方持有 l.mu，c 已经离队。
func (l *limitListener) attach(c *limitConn, p connPhase) {
	c.phase = p
	if q := l.queue(p); q != nil {
		c.since = time.Now()
		c.prev = q.tail
		if q.tail == nil {
			q.head = c
		} else {
			q.tail.next = c
		}
		q.tail = c
	}
}

func (l *limitListener) add(c *limitConn) {
	l.mu.Lock()
	l.attach(c, phaseWaiting)
	l.mu.Unlock()
}

func (l *limitListener) setPhase(c *limitConn, p connPhase) {
	l.mu.Lock()
	if c.phase != phaseDetached {
		l.detach(c)
		l.attach(c, p)
	}
	l.mu.Unlock()
}

// 满额只看两个队首。最老的等待者还在保护期内，后面的也都不能踢。
// 先在锁内摘掉，调用方再在锁外 Close 归还名额。
func (l *limitListener) pickVictim(now time.Time) *limitConn {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.idle.head
	if c == nil {
		c = l.waiting.head
		if c == nil || now.Sub(c.since) < evictMinWait {
			return nil
		}
	}
	l.detach(c)
	return c
}

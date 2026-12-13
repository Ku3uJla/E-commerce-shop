package main

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

const (
	rateWindow  = 15 * time.Minute
	globalLimit = 100
	loginLimit  = 5
)

type bucket struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	global    map[string]bucket
	login     map[string]bucket
	nextSweep time.Time
	now       func() time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		global: make(map[string]bucket),
		login:  make(map[string]bucket),
		now:    time.Now,
	}
}

func (l *rateLimiter) allow(w http.ResponseWriter, remoteAddr string, isLogin bool) bool {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		ip = remoteAddr
	}
	if addr, err := netip.ParseAddr(ip); err == nil {
		ip = addr.Unmap().String()
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextSweep) {
		removeExpired(l.global, now)
		removeExpired(l.login, now)
		l.nextSweep = now.Add(rateWindow)
	}

	current, allowed := consume(l.global, ip, now, globalLimit)
	limit := globalLimit
	if allowed && isLogin {
		loginWindow, loginAllowed := consume(l.login, ip, now, loginLimit)
		if !loginAllowed || loginLimit-loginWindow.count <= globalLimit-current.count {
			current, limit = loginWindow, loginLimit
		}
		allowed = loginAllowed
	}

	headers := w.Header()
	headers.Set("X-RateLimit-Limit", strconv.Itoa(limit))
	headers.Set("X-RateLimit-Remaining", strconv.Itoa(limit-current.count))
	headers.Set("X-RateLimit-Reset", strconv.FormatInt(current.reset.Unix(), 10))
	if !allowed {
		delay := (current.reset.Sub(now) + time.Second - 1) / time.Second
		headers.Set("Retry-After", strconv.FormatInt(int64(delay), 10))
	}
	return allowed
}

func consume(buckets map[string]bucket, ip string, now time.Time, limit int) (bucket, bool) {
	current := buckets[ip]
	if !now.Before(current.reset) {
		current = bucket{reset: now.Add(rateWindow)}
	}
	if current.count == limit {
		return current, false
	}
	current.count++
	buckets[ip] = current
	return current, true
}

func removeExpired(buckets map[string]bucket, now time.Time) {
	for ip, current := range buckets {
		if !now.Before(current.reset) {
			delete(buckets, ip)
		}
	}
}

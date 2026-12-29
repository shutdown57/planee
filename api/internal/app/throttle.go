package app

import (
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// attemptLimit allows max attempts per key in a fixed window that opens at the first one.
// shortcut: counts live in this process, move them to Valkey when running several API instances.
type attemptLimit struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	entries map[string]attemptWindow
	swept   time.Time
}

type attemptWindow struct {
	count int
	ends  time.Time
}

func newAttemptLimit(max int, window time.Duration) *attemptLimit {
	return &attemptLimit{max: max, window: window, entries: map[string]attemptWindow{}, swept: time.Now()}
}

// take reserves an attempt before the work starts, so parallel requests cannot pass the limit together.
func (l *attemptLimit) take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.swept) >= l.window {
		for key, entry := range l.entries {
			if !now.Before(entry.ends) {
				delete(l.entries, key)
			}
		}
		l.swept = now
	}
	entry := l.entries[key]
	if !now.Before(entry.ends) {
		entry = attemptWindow{ends: now.Add(l.window)}
	}
	if entry.count >= l.max {
		return false
	}
	entry.count++
	l.entries[key] = entry
	return true
}

func (l *attemptLimit) refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if entry, ok := l.entries[key]; ok && entry.count > 0 {
		entry.count--
		l.entries[key] = entry
	}
}

func (l *attemptLimit) clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// visitorAddress reads the forwarded addresses from the right. Caddy adds the one that connected to it, and each trusted
// proxy vouches for the one before. Everything further left can be made up by the visitor.
func (a *App) visitorAddress(c fiber.Ctx) netip.Addr {
	remote, _ := netip.AddrFromSlice(c.RequestCtx().RemoteIP())
	address := remote.Unmap()
	if !c.IsProxyTrusted() {
		return address
	}
	var proxies []netip.Prefix
	if settings, err := a.settings(c.Context()); err == nil {
		proxies = settings.proxies
	}
	hops := strings.Split(c.Get(fiber.HeaderXForwardedFor), ",")
	for _, hop := range slices.Backward(hops) {
		next, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil {
			break
		}
		address = next.Unmap().WithZone("")
		if !slices.ContainsFunc(proxies, func(proxy netip.Prefix) bool { return proxy.Contains(address) }) {
			break
		}
	}
	return address
}

// visitorKey groups IPv6 by /64, the smallest network usually given to one customer.
func (a *App) visitorKey(c fiber.Ctx) string {
	address := a.visitorAddress(c)
	if address.Is4() {
		return address.String()
	}
	return netip.PrefixFrom(address, 64).Masked().String()
}

func (a *App) visitorLimit(max int, failuresOnly bool) fiber.Handler {
	return limiter.New(limiter.Config{
		Max: max, Expiration: time.Minute, KeyGenerator: a.visitorKey, SkipSuccessfulRequests: failuresOnly,
		LimitReached: func(c fiber.Ctx) error {
			a.authBlocked.Add(1)
			return problem(429, "rateLimited", "Too many attempts. Try again shortly.")
		},
	})
}

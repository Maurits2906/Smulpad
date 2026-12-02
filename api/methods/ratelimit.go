package methods

import (
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// visitorIdleTimeout is how long an IP address is remembered after its last
// request (or after its block ends). After that it starts again with a full
// bucket.
const visitorIdleTimeout = 5 * time.Minute

// RateLimiter limits how many requests each IP address may make.
//
// It uses a token bucket per IP: the bucket holds at most burst tokens, every
// request takes one, and tokens are refilled at a steady rate. A user can
// do a short burst of requests, but not keep going faster than the rate.
//
// An IP address that goes over the limit is blocked for a while: during
// the block every request is refused, however slowly it comes in.
type RateLimiter struct {
	limit    rate.Limit
	burst    int
	blockFor time.Duration
	proxies  []netip.Prefix // reverse proxies whose X-Forwarded-For we believe

	mu       sync.Mutex
	visitors map[string]*visitor
}

type visitor struct {
	limiter      *rate.Limiter
	lastSeen     time.Time
	blockedUntil time.Time // zero if never blocked
}

// NewRateLimiter allows perMinute requests per minute per IP address, with
// bursts of up to burst requests at once. An IP address that goes over the
// limit is blocked for blockFor. proxies are the addresses of our own reverse
// proxies, see clientIP; it may be empty.
func NewRateLimiter(perMinute, burst int, blockFor time.Duration, proxies []netip.Prefix) *RateLimiter {
	rl := &RateLimiter{
		limit:    rate.Limit(float64(perMinute) / 60),
		burst:    burst,
		blockFor: blockFor,
		proxies:  proxies,
		visitors: make(map[string]*visitor),
	}
	go rl.cleanup()
	return rl
}

// Middleware wraps a handler: requests over the limit, or from a blocked IP
// address, get 429 Too Many Requests with a Retry-After header instead of
// reaching the handler.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := rl.allow(visitorKey(clientIP(r, rl.proxies)), time.Now()); !ok {
			seconds := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			WriteError(w, http.StatusTooManyRequests,
				fmt.Sprintf("te veel zoekopdrachten, probeer opnieuw over %d seconden", seconds))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allow reports whether a request from ip at time now may go through. If
// not, it also returns how long until the IP address may try again.
func (rl *RateLimiter) allow(ip string, now time.Time) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	v, ok := rl.visitors[ip]
	if !ok {
		v = &visitor{limiter: rate.NewLimiter(rl.limit, rl.burst)}
		rl.visitors[ip] = v
	}
	v.lastSeen = now

	if now.Before(v.blockedUntil) {
		return false, v.blockedUntil.Sub(now)
	}
	if !v.limiter.AllowN(now, 1) {
		v.blockedUntil = now.Add(rl.blockFor)
		return false, rl.blockFor
	}
	return true, 0
}

// cleanup regularly forgets IP addresses that have been quiet for a while,
// so the map doesn't keep growing. Blocked IP addresses are kept until
// their block is over.
func (rl *RateLimiter) cleanup() {
	for range time.Tick(time.Minute) {
		now := time.Now()
		rl.mu.Lock()
		for ip, v := range rl.visitors {
			if now.Sub(v.lastSeen) > visitorIdleTimeout && now.After(v.blockedUntil) {
				delete(rl.visitors, ip)
			}
		}
		rl.mu.Unlock()
	}
}

// clientIP returns the IP address of the client, or the zero Addr if it is
// unknown.
//
// Clients can set the X-Forwarded-For header to anything, which would let
// them dodge the limit. So it is only used when the request comes from one of
// our own proxies. Every proxy adds the address it got the request from at
// the end, so the last address that is not a proxy of ours is the client;
// everything before it can be made up.
func clientIP(r *http.Request, proxies []netip.Prefix) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	ip := remote.Addr().Unmap()

	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, s := range slices.Backward(forwarded) {
		if !isProxy(ip, proxies) {
			break
		}
		next, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil {
			break
		}
		ip = next.Unmap()
	}
	return ip
}

func isProxy(ip netip.Addr, proxies []netip.Prefix) bool {
	return slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(ip.WithZone("")) })
}

// visitorKey returns the key under which an IP address is limited. An IPv6
// user usually gets a whole /64 network, so that counts as one visitor.
func visitorKey(ip netip.Addr) string {
	if ip.Is6() {
		return netip.PrefixFrom(ip.WithZone(""), 64).Masked().String()
	}
	return ip.String()
}

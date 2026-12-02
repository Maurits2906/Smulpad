package methods

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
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
// limit is blocked for blockFor.
func NewRateLimiter(perMinute, burst int, blockFor time.Duration) *RateLimiter {
	rl := &RateLimiter{
		limit:    rate.Limit(float64(perMinute) / 60),
		burst:    burst,
		blockFor: blockFor,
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
		if ok, wait := rl.allow(clientIP(r), time.Now()); !ok {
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

// clientIP returns the IP address of the client, without the port.
//
// It deliberately ignores the X-Forwarded-For header: clients can set it to
// anything, which would let them dodge the limit.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

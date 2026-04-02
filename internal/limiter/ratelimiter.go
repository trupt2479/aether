package limiter

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// atomicFixedWindow is our optimized Redis Lua script ensuring atomicity
// to guarantee our sub-2ms latency target and prevent race conditions.
var atomicFixedWindow = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if tonumber(current) == 1 then
    redis.call("EXPIRE", KEYS[1], tonumber(ARGV[2]))
end
if tonumber(current) > tonumber(ARGV[1]) then
    return 0
end
return 1
`)

type RateLimiter struct {
	client *redis.Client
	limit  int
	window int // stored in seconds
}

func NewRateLimiter(client *redis.Client, limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		client: client,
		limit:  limit,
		window: int(window.Seconds()),
	}
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract IP from RemoteAddr
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
			// Graceful fallback if proxy strings append ports or behave unexpectedly
			if colonIdx := strings.LastIndex(ip, ":"); colonIdx != -1 {
				ip = ip[:colonIdx]
			}
		}

		if ip == "" {
			ip = "unknown_ip"
		}

		key := "rate_limit:" + ip

		// Execute Lua script natively using the payload and request context
		result, err := atomicFixedWindow.Run(r.Context(), rl.client, []string{key}, rl.limit, rl.window).Result()
		if err != nil {
			// Fail-open or hard fail dependent on SLA rules. 
			// Let's hard fail for strict predictability on internal errors.
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		allowed, ok := result.(int64)
		if !ok {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		if allowed == 0 {
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}

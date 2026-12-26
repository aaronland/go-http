package altcha

import (
	"sync"
	"time"
)

// rate_limiter counts requests for each session in the current clock minute. All the counts are discarded
// when a new minute starts, so memory is only used by sessions active in the current one.
type rate_limiter struct {
	mu     sync.Mutex
	limit  int
	minute int64
	counts map[string]int
}

func newRateLimiter(limit int) *rate_limiter {
	return &rate_limiter{
		limit:  limit,
		counts: make(map[string]int),
	}
}

// allow records a request by session 'id' at 'now'. It returns zero if the request is within the limit and
// otherwise the time remaining until the session may make another.
func (l *rate_limiter) allow(id string, now time.Time) time.Duration {

	l.mu.Lock()
	defer l.mu.Unlock()

	// Only move forwards: concurrent requests may arrive here slightly out of order.
	minute := now.Unix() / 60

	if minute > l.minute {
		l.minute = minute
		clear(l.counts)
	}

	if l.counts[id] >= l.limit {
		return time.Duration(60-now.Unix()%60) * time.Second
	}

	l.counts[id]++
	return 0
}

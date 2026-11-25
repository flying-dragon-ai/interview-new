// Package hot 承载热路径内存态：限流计数、钱包额度、路由状态。
// 全部留在 Go 进程内存，atomic + 细粒度锁控制并发，不穿透磁盘。
package hot

import (
	"sync"
	"sync/atomic"
	"time"
)

// 限流参数与 api/_lib/ratelimit.ts 逐字对齐。
const (
	IPWindowMs         = 60 * 1000
	IPMaxRequests      = 60
	GlobalMaxRequests  = 600
	SessionMaxLLMCalls = 400
	sessionWindowMs    = 30 * 60 * 1000
	evictThreshold     = 5000
)

type bucket struct {
	mu      sync.Mutex
	count   int64
	resetAt int64
}

func (b *bucket) take(max int64, now, window int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now >= b.resetAt {
		b.count = 0
		b.resetAt = now + window
	}
	if b.count >= max {
		return false
	}
	b.count++
	return true
}

func (b *bucket) retryAfter(now int64) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.resetAt - now
}

// shard 是按 key 细粒度锁的分片表。
type shard struct {
	mu sync.Mutex
	m  map[string]*bucket
}

const shardCount = 16

// Limiter 是 /api/llm 等入口的内存限流器（单进程权威，不再依赖 Redis）。
type Limiter struct {
	ipShards      [shardCount]shard
	sessionShards [shardCount]shard
	global        bucket
	ipTotal       atomic.Int64
	sessionTotal  atomic.Int64
}

func NewLimiter() *Limiter {
	l := &Limiter{}
	for i := range l.ipShards {
		l.ipShards[i].m = make(map[string]*bucket)
		l.sessionShards[i].m = make(map[string]*bucket)
	}
	return l
}

func shardIndex(key string) int {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return int(h % shardCount)
}

func (l *Limiter) bucketOf(shards *[shardCount]shard, key string, now, window int64, total *atomic.Int64) *bucket {
	s := &shards[shardIndex(key)]
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.m[key]
	if !ok {
		b = &bucket{resetAt: now + window}
		s.m[key] = b
		total.Add(1)
	}
	if len(s.m) > evictThreshold/shardCount {
		l.evictLocked(s, now)
	}
	return b
}

// evictLocked 定向淘汰过期桶；仍超额则按 resetAt 淘汰最旧（防内存膨胀）。
func (l *Limiter) evictLocked(s *shard, now int64) {
	for k, v := range s.m {
		v.mu.Lock()
		expired := v.resetAt <= now
		v.mu.Unlock()
		if expired {
			delete(s.m, k)
		}
	}
	if len(s.m) <= evictThreshold/shardCount {
		return
	}
	for len(s.m) > evictThreshold/shardCount {
		var oldestKey string
		var oldestReset int64 = 1 << 62
		for k, v := range s.m {
			v.mu.Lock()
			r := v.resetAt
			v.mu.Unlock()
			if r < oldestReset {
				oldestReset, oldestKey = r, k
			}
		}
		if oldestKey == "" {
			return
		}
		delete(s.m, oldestKey)
	}
}

// RateLimitResult 与 TS RateLimitResult 对齐。
type RateLimitResult struct {
	Allowed      bool
	Reason       string
	RetryAfterMs int64
}

// Check 依次过 IP 桶、全局桶、会话桶。now 单位毫秒（可注入供测试）。
func (l *Limiter) Check(ip string, sessionID string, now int64) RateLimitResult {
	if now == 0 {
		now = time.Now().UnixMilli()
	}
	key := ip
	if key == "" {
		key = "anonymous"
	}
	ipB := l.bucketOf(&l.ipShards, key, now, IPWindowMs, &l.ipTotal)
	if !ipB.take(IPMaxRequests, now, IPWindowMs) {
		return RateLimitResult{false, "ip_rate_limited", ipB.retryAfter(now)}
	}
	if !l.global.take(GlobalMaxRequests, now, IPWindowMs) {
		return RateLimitResult{false, "global_rate_limited", l.global.retryAfter(now)}
	}
	if sessionID != "" {
		sB := l.bucketOf(&l.sessionShards, sessionID, now, sessionWindowMs, &l.sessionTotal)
		sB.mu.Lock()
		if now >= sB.resetAt {
			sB.count = 0
			sB.resetAt = now + sessionWindowMs
		}
		if sB.count >= SessionMaxLLMCalls {
			retry := sB.resetAt - now
			sB.mu.Unlock()
			return RateLimitResult{false, "session_limit", retry}
		}
		sB.count++
		sB.mu.Unlock()
	}
	return RateLimitResult{Allowed: true}
}

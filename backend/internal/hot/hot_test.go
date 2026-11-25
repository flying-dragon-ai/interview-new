package hot

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"interview/backend/internal/db"
	"interview/backend/internal/writer"
)

// 限流语义与 TS ratelimit 对齐：IP 60/min、全局 600/min、会话 400/30min。
func TestLimiterIPWindow(t *testing.T) {
	l := NewLimiter()
	now := int64(1_000_000)
	for i := 0; i < IPMaxRequests; i++ {
		if r := l.Check("1.2.3.4", "", now); !r.Allowed {
			t.Fatalf("第 %d 次被拒: %+v", i, r)
		}
	}
	r := l.Check("1.2.3.4", "", now)
	if r.Allowed || r.Reason != "ip_rate_limited" || r.RetryAfterMs <= 0 {
		t.Fatalf("超限结果 = %+v", r)
	}
	// 窗口滚动后恢复
	if r := l.Check("1.2.3.4", "", now+IPWindowMs); !r.Allowed {
		t.Fatalf("窗口滚动后仍被拒: %+v", r)
	}
	// 其它 IP 不受影响
	if r := l.Check("5.6.7.8", "", now); !r.Allowed {
		t.Fatal("其它 IP 被误伤")
	}
}

func TestLimiterSessionCap(t *testing.T) {
	l := NewLimiter()
	now := int64(2_000_000)
	for i := 0; i < SessionMaxLLMCalls; i++ {
		ip := "9." + itoa(i/65536%256) + "." + itoa(i/256%256) + "." + itoa(i%256)
		if r := l.Check(ip, "42", now); !r.Allowed {
			t.Fatalf("会话第 %d 次被拒: %+v", i, r)
		}
	}
	r := l.Check("9.1.2.3", "42", now)
	if r.Allowed || r.Reason != "session_limit" {
		t.Fatalf("会话超限结果 = %+v", r)
	}
	// 同 IP 不同会话不受影响
	if r := l.Check("9.1.2.3", "43", now); !r.Allowed {
		t.Fatal("其它会话被误伤")
	}
}

func TestLimiterGlobalCap(t *testing.T) {
	l := NewLimiter()
	now := int64(3_000_000)
	// 每个 IP 只发 1 次，打满全局 600
	for i := 0; i < GlobalMaxRequests; i++ {
		ip := "10.0." + itoa(i/250) + "." + itoa(i%250+1)
		if r := l.Check(ip, "", now); !r.Allowed {
			t.Fatalf("全局第 %d 次被拒: %+v", i, r)
		}
	}
	r := l.Check("172.16.0.1", "", now)
	if r.Allowed || r.Reason != "global_rate_limited" {
		t.Fatalf("全局超限结果 = %+v", r)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func newQuota(t *testing.T) (*Quota, *db.DB, *writer.Writer) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "q.db"), db.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w := writer.New(d, nil)
	w.Start()
	t.Cleanup(func() {
		_ = w.Shutdown(context.Background())
		_ = d.Close()
	})
	return NewQuota(d, w), d, w
}

// 额度热路径：预扣/发放/回滚 + 组提交落盘 + 重启恢复。
func TestQuotaPreDeductAndRecover(t *testing.T) {
	q, d, w := newQuota(t)
	addr := "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	q.Grant(addr, 10)
	if got := q.Balance(addr); got != 10 {
		t.Fatalf("Balance = %d, want 10", got)
	}
	if !q.PreDeduct(addr, 3) {
		t.Fatal("PreDeduct(3) 失败")
	}
	if q.PreDeduct(addr, 100) {
		t.Fatal("余额不足竟然预扣成功")
	}
	if got := q.Balance(addr); got != 7 {
		t.Fatalf("Balance = %d, want 7", got)
	}
	q.Refund(addr, 3)
	_ = w.Shutdown(context.Background())

	// 重启恢复：新 Quota 从快照表 Load。
	q2 := NewQuota(d, writer.New(d, nil))
	if err := q2.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := q2.Balance(addr); got != 10 {
		t.Fatalf("恢复后 Balance = %d, want 10", got)
	}
}

// 并发预扣不超卖：100 点额度，200 个 goroutine 各扣 1，恰好成功 100 次。
func TestQuotaConcurrentNoOverdraft(t *testing.T) {
	q, _, _ := newQuota(t)
	addr := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	q.Grant(addr, 100)
	done := make(chan bool, 200)
	for i := 0; i < 200; i++ {
		go func() { done <- q.PreDeduct(addr, 1) }()
	}
	ok := 0
	for i := 0; i < 200; i++ {
		if <-done {
			ok++
		}
	}
	if ok != 100 {
		t.Fatalf("成功预扣 %d 次, want 100（超卖或漏扣）", ok)
	}
	if got := q.Balance(addr); got != 0 {
		t.Fatalf("Balance = %d, want 0", got)
	}
}

var _ = time.Now

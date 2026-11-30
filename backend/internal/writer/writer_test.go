package writer

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"interview/backend/internal/db"
	"interview/backend/internal/dbtest"
)

func newTestWriter(t *testing.T) (*Writer, *db.DB) {
	t.Helper()
	d := dbtest.Open(t, db.Options{})
	w := New(d, nil)
	return w, d
}

func insertAvatar(name string) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO avatars (name) VALUES ($1)", name)
		return err
	}
}

func count(t *testing.T, d *db.DB) int64 {
	t.Helper()
	var n int64
	if err := d.Read.QueryRow("SELECT COUNT(*) FROM avatars").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 组提交：异步事件批量落盘；Shutdown Drain 后一条不丢。
func TestGroupCommitDrain(t *testing.T) {
	w, d := newTestWriter(t)
	w.Start()
	const n = 500
	for i := 0; i < n; i++ {
		if err := w.SubmitAsync(insertAvatar("x")); err != nil {
			t.Fatalf("SubmitAsync: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := w.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := count(t, d); got != n {
		t.Fatalf("落盘 %d 条, want %d（Drain 丢数据）", got, n)
	}
	committed, batches, _ := w.Stats()
	if committed != n {
		t.Fatalf("committed = %d, want %d", committed, n)
	}
	if batches >= n {
		t.Fatalf("batches = %d，没有发生合并（应远小于事件数）", batches)
	}
	if batches < 2 {
		t.Fatalf("batches = %d, want >= 2", batches)
	}
}

// Submit 同步确认：返回时数据已持久化（支付状态迁移路径）。
func TestSubmitAck(t *testing.T) {
	w, d := newTestWriter(t)
	w.Start()
	defer func() { _ = w.Shutdown(context.Background()) }()
	if err := w.Submit(context.Background(), insertAvatar("paid")); err != nil {
		t.Fatal(err)
	}
	if got := count(t, d); got != 1 {
		t.Fatalf("Submit 返回后读不到数据: %d", got)
	}
}

// 停机后拒绝新事件。
func TestSubmitAfterShutdown(t *testing.T) {
	w, _ := newTestWriter(t)
	w.Start()
	_ = w.Shutdown(context.Background())
	if err := w.SubmitAsync(insertAvatar("late")); err != ErrClosed {
		t.Fatalf("Shutdown 后 SubmitAsync = %v, want ErrClosed", err)
	}
	if err := w.Submit(context.Background(), insertAvatar("late")); err != ErrClosed {
		t.Fatalf("Shutdown 后 Submit = %v, want ErrClosed", err)
	}
}

// 单事件失败只能回滚它自己：同批其他用户的写入必须提交（请求 ctx 取消不得连坐）。
func TestCommitIsolatesEventFailure(t *testing.T) {
	w, d := newTestWriter(t)
	failing := &Event{Apply: func(*sql.Tx) error { return errors.New("client canceled") }}
	ok := &Event{Apply: insertAvatar("kept")}
	if err := w.commit([]*Event{failing, ok}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if failing.err == nil {
		t.Fatal("失败事件未记录错误")
	}
	if ok.err != nil {
		t.Fatalf("同批成功事件被连坐: %v", ok.err)
	}
	if got := count(t, d); got != 1 {
		t.Fatalf("成功事件落盘 %d 条, want 1", got)
	}
}

// 队列满：未启动消费协程时，8192 容量满后 SubmitAsync 立即报 ErrQueueFull。
func TestQueueFull(t *testing.T) {
	w, _ := newTestWriter(t)
	for i := 0; i < QueueCapacity; i++ {
		if err := w.SubmitAsync(insertAvatar("x")); err != nil {
			t.Fatalf("第 %d 条入队失败: %v", i, err)
		}
	}
	if err := w.SubmitAsync(insertAvatar("overflow")); err != ErrQueueFull {
		t.Fatalf("队列满后 = %v, want ErrQueueFull", err)
	}
}

// 并发 Submit + Shutdown 竞态：已入队事件必须全部落盘或明确拒绝，不许静默丢失。
func TestConcurrentSubmitShutdown(t *testing.T) {
	w, d := newTestWriter(t)
	w.Start()
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				err := w.SubmitAsync(insertAvatar("x"))
				if err == nil {
					mu.Lock()
					accepted++
					mu.Unlock()
				} else if err != ErrClosed {
					t.Errorf("意外错误: %v", err)
				}
			}
		}()
	}
	time.Sleep(5 * time.Millisecond)
	_ = w.Shutdown(context.Background())
	wg.Wait()
	if got := count(t, d); got != int64(accepted) {
		t.Fatalf("落盘 %d != 已接收 %d（静默丢数据）", got, accepted)
	}
}

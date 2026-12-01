// Package writer 实现异步组提交落盘。
//
// 容量 8192 的带缓冲 channel 接收写入事件；后台单一写协程按
// 「每 15ms 或攒满 64 条」合并成一个 PostgreSQL 事务批量提交。
// 优雅停机：Shutdown 先拒绝新事件，再 Drain 排空队列并 flush 最后一批，
// 保证已接收的事件全部落盘后才返回。
package writer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"interview/backend/internal/db"
)

const (
	QueueCapacity = 8192
	BatchSize     = 64
	FlushInterval = 15 * time.Millisecond
)

var (
	ErrClosed    = errors.New("writer 已关闭")
	ErrQueueFull = errors.New("写入队列已满")
)

// Event 是一次待落盘的写入。Apply 在组提交事务内执行；err 由写协程回填。
type Event struct {
	Apply func(tx *sql.Tx) error
	ack   chan error
	err   error
}

// Writer 是单写协程的组提交器。
type Writer struct {
	database *db.DB
	ch       chan *Event
	quit     chan struct{}
	done     chan struct{}
	log      *slog.Logger

	// sendMu 保证「检查 closed + 入队」与 Shutdown 的关闭动作互斥，
	// 杜绝 close 后仍有事件塞进 channel 导致丢数据。
	sendMu sync.RWMutex
	closed bool

	once      sync.Once
	committed atomic.Int64
	batches   atomic.Int64
	dropped   atomic.Int64
}

func New(d *db.DB, log *slog.Logger) *Writer {
	if log == nil {
		log = slog.Default()
	}
	return &Writer{
		database: d,
		ch:       make(chan *Event, QueueCapacity),
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
		log:      log,
	}
}

// Start 启动后台写协程。
func (w *Writer) Start() { go w.loop() }

// Submit 入队并等待所在批次提交完成（支付状态迁移等需要持久化确认的路径）。
func (w *Writer) Submit(ctx context.Context, apply func(tx *sql.Tx) error) error {
	e := &Event{Apply: apply, ack: make(chan error, 1)}
	if err := w.enqueue(e); err != nil {
		return err
	}
	select {
	case err := <-e.ack:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SubmitAsync 入队即返回（扣费快照、日志等热路径）；队列满时立即报 ErrQueueFull，
// 调用方可回退同步写。Shutdown 的 Drain 保证已入队事件不丢。
func (w *Writer) SubmitAsync(apply func(tx *sql.Tx) error) error {
	e := &Event{Apply: apply}
	w.sendMu.RLock()
	defer w.sendMu.RUnlock()
	if w.closed {
		return ErrClosed
	}
	select {
	case w.ch <- e:
		return nil
	default:
		w.dropped.Add(1)
		return ErrQueueFull
	}
}

func (w *Writer) enqueue(e *Event) error {
	w.sendMu.RLock()
	defer w.sendMu.RUnlock()
	if w.closed {
		return ErrClosed
	}
	select {
	case w.ch <- e:
		return nil
	case <-w.quit:
		return ErrClosed
	}
}

// loop 是唯一的写协程：15ms ticker 或 64 条满批触发 flush。
func (w *Writer) loop() {
	defer close(w.done)
	ticker := time.NewTicker(FlushInterval)
	defer ticker.Stop()
	batch := make([]*Event, 0, BatchSize)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := w.commit(batch); err != nil {
			w.log.Error("组提交失败", "count", len(batch), "error", err)
		}
		ok := int64(0)
		for _, e := range batch {
			if e.err == nil {
				ok++
			} else {
				w.log.Warn("组提交事件失败", "error", e.err)
			}
			if e.ack != nil {
				e.ack <- e.err
			}
		}
		if ok > 0 {
			w.committed.Add(ok)
			w.batches.Add(1)
		}
		batch = batch[:0]
	}

	for {
		select {
		case e := <-w.ch:
			batch = append(batch, e)
			if len(batch) >= BatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-w.quit:
			// Drain：排空 channel 中已接收的事件，最后一批也必须落盘。
			for {
				select {
				case e := <-w.ch:
					batch = append(batch, e)
					if len(batch) >= BatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

// commit 在 WriteMu + 单连接 + immediate 事务下批量提交。
// 每个事件包在 SAVEPOINT 里：某个请求的 ctx 被取消只会回滚它自己，
// 不会把同批其他用户的事件一起回滚（请求 A 断开不得让 B 的支付/转写失败）。
func (w *Writer) commit(batch []*Event) error {
	w.database.WriteMu.Lock()
	defer w.database.WriteMu.Unlock()
	tx, err := w.database.Write.Begin()
	if err != nil {
		for _, e := range batch {
			e.err = err
		}
		return err
	}
	for i, e := range batch {
		e.err = nil
		sp := fmt.Sprintf("event_%d", i)
		if _, err := tx.Exec("SAVEPOINT " + sp); err != nil {
			for _, rest := range batch[i:] {
				rest.err = err
			}
			break
		}
		if err := e.Apply(tx); err != nil {
			e.err = err
			_, _ = tx.Exec("ROLLBACK TO SAVEPOINT " + sp)
			_, _ = tx.Exec("RELEASE SAVEPOINT " + sp)
			continue
		}
		if _, err := tx.Exec("RELEASE SAVEPOINT " + sp); err != nil {
			for _, rest := range batch[i:] {
				rest.err = err
			}
			break
		}
	}
	if err := tx.Commit(); err != nil {
		for _, e := range batch {
			if e.err == nil {
				e.err = err
			}
		}
		return err
	}
	return nil
}

// Shutdown 拒绝新事件 → 等发送方退出 → Drain 排空 → flush → 返回。
func (w *Writer) Shutdown(ctx context.Context) error {
	w.once.Do(func() {
		w.sendMu.Lock()
		w.closed = true
		close(w.quit)
		w.sendMu.Unlock()
	})
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stats 返回观测计数（测试与 /healthz 用）。
func (w *Writer) Stats() (committed, batches, dropped int64) {
	return w.committed.Load(), w.batches.Load(), w.dropped.Load()
}

// Pending 返回队列中待落盘事件数。
func (w *Writer) Pending() int { return len(w.ch) }

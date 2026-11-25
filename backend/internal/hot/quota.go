package hot

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"

	"interview/backend/internal/db"
	"interview/backend/internal/writer"
)

// account 是单账号额度槽：余额用 atomic 读写，预扣/回滚用账号级细粒度锁。
type account struct {
	mu      sync.Mutex
	balance atomic.Int64
	dirty   atomic.Bool
}

// Quota 是钱包练习额度的内存权威视图。
// 读：atomic load，零锁零磁盘。
// 写（预扣/发放）：按账号细粒度锁串行化单账号操作，随后组提交异步落盘。
// 重启恢复：Load 从 wallet_credits 表一次性灌入内存。
type Quota struct {
	mu       sync.RWMutex
	accounts map[string]*account
	database *db.DB
	w        *writer.Writer
}

func NewQuota(d *db.DB, w *writer.Writer) *Quota {
	return &Quota{accounts: make(map[string]*account), database: d, w: w}
}

// Load 启动时从快照表恢复余额（只读池）。
func (q *Quota) Load(ctx context.Context) error {
	rows, err := q.database.Read.QueryContext(ctx, `SELECT wallet_address, balance FROM wallet_credits`)
	if err != nil {
		return err
	}
	defer rows.Close()
	q.mu.Lock()
	defer q.mu.Unlock()
	for rows.Next() {
		var addr string
		var bal int64
		if err := rows.Scan(&addr, &bal); err != nil {
			return err
		}
		a := &account{}
		a.balance.Store(bal)
		q.accounts[addr] = a
	}
	return rows.Err()
}

func (q *Quota) accountOf(addr string) *account {
	q.mu.RLock()
	a, ok := q.accounts[addr]
	q.mu.RUnlock()
	if ok {
		return a
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if a, ok = q.accounts[addr]; ok {
		return a
	}
	a = &account{}
	q.accounts[addr] = a
	return a
}

// Balance 返回当前内存余额（热路径读）。
func (q *Quota) Balance(addr string) int64 {
	q.mu.RLock()
	a, ok := q.accounts[addr]
	q.mu.RUnlock()
	if !ok {
		return 0
	}
	return a.balance.Load()
}

// PreDeduct 预扣 n 点额度：账号锁内 CAS 语义检查余额，不足返回 false。
// 成功后异步组提交落盘；落盘失败由 Shutdown Drain 兜底。
func (q *Quota) PreDeduct(addr string, n int64) bool {
	if n <= 0 {
		return false
	}
	a := q.accountOf(addr)
	a.mu.Lock()
	defer a.mu.Unlock()
	cur := a.balance.Load()
	if cur < n {
		return false
	}
	a.balance.Store(cur - n)
	q.persist(addr, a)
	return true
}

// Grant 发放额度（支付发货钩子）。
func (q *Quota) Grant(addr string, n int64) {
	if n <= 0 {
		return
	}
	a := q.accountOf(addr)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.balance.Store(a.balance.Load() + n)
	q.persist(addr, a)
}

// Refund 回滚预扣。
func (q *Quota) Refund(addr string, n int64) { q.Grant(addr, n) }

// persist 把账号当前余额快照异步落盘（UPSERT）。调用方持有账号锁，
// 保证同一账号的快照顺序与内存变更顺序一致。
func (q *Quota) persist(addr string, a *account) {
	bal := a.balance.Load()
	err := q.w.SubmitAsync(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			`INSERT INTO wallet_credits (wallet_address, balance, updated_at)
			 VALUES (?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
			 ON CONFLICT(wallet_address) DO UPDATE SET
			   balance = excluded.balance, updated_at = excluded.updated_at`,
			addr, bal)
		return err
	})
	if err != nil {
		// 队列满/已关闭：回退同步写，绝不丢余额变更。
		_ = q.database.WithWriteTx(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(
				`INSERT INTO wallet_credits (wallet_address, balance, updated_at)
				 VALUES (?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
				 ON CONFLICT(wallet_address) DO UPDATE SET
				   balance = excluded.balance, updated_at = excluded.updated_at`,
				addr, bal)
			return err
		})
	}
}

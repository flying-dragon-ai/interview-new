// Package store 是数据访问层：读走 ReadDB，写走组提交器（单写协程批量事务）。
// 行以 map[string]any 返回，JSON 形状与 PG 时代 SELECT * 完全一致
//（JSONB 列解析回对象、BOOLEAN 列保持 bool、TIMESTAMPTZ 转 RFC3339 毫秒串），前端零改动。
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"interview/backend/internal/db"
	"interview/backend/internal/writer"
)

type Store struct {
	DB *db.DB
	W  *writer.Writer
}

func New(d *db.DB, w *writer.Writer) *Store { return &Store{DB: d, W: w} }

// ---- 通用行扫描 ----

// normalizeValue 把驱动返回值转成 JSON 友好的形态。
func normalizeValue(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(t)
	case time.Time:
		return t.UTC().Format("2006-01-02T15:04:05.000Z")
	default:
		return v
	}
}

func scanRows(rows *sql.Rows) ([]map[string]any, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			row[c] = normalizeValue(vals[i])
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func queryMaps(ctx context.Context, d *sql.DB, query string, args ...any) ([]map[string]any, error) {
	rows, err := d.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

// parseJSONFields 把 JSONB 列解析回对象（pgx 以 []byte 返回，已转 string）。
func parseJSONFields(row map[string]any, fields ...string) {
	for _, f := range fields {
		s, ok := row[f].(string)
		if !ok || s == "" {
			row[f] = nil
			continue
		}
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			row[f] = nil
			continue
		}
		row[f] = v
	}
}

func fixSession(row map[string]any) {
	parseJSONFields(row, "roles")
}

// ---- sessions ----

// CreateSessionInput 对齐 insertSessionAdaptive 的参数（新 schema 单路径）。
type CreateSessionInput struct {
	Company       string
	JobTitle      string
	Topic         string
	TopicType     string
	Roles         any // 已解析的角色卡数组
	VoiceEnabled  bool
	CameraEnabled bool
	UserID        *int64
	WalletAddress *string
	Format        string
}

func (s *Store) CreateSession(ctx context.Context, in CreateSessionInput) (map[string]any, error) {
	rolesJSON, err := json.Marshal(in.Roles)
	if err != nil {
		return nil, err
	}
	var row map[string]any
	err = s.W.Submit(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`INSERT INTO sessions (company, job_title, topic, topic_type, roles, voice_enabled, camera_enabled, status, user_id, wallet_address, format, started_at)
			 VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, 'DISCUSSING', $8, $9, $10, now()) RETURNING *`,
			in.Company, in.JobTitle, in.Topic, in.TopicType, string(rolesJSON),
			in.VoiceEnabled, in.CameraEnabled, in.UserID, in.WalletAddress, in.Format)
		if err != nil {
			return err
		}
		defer rows.Close()
		list, err := scanRows(rows)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return fmt.Errorf("会话插入后读取失败")
		}
		row = list[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	fixSession(row)
	return row, nil
}

func (s *Store) GetSession(ctx context.Context, id int64) (map[string]any, error) {
	rows, err := queryMaps(ctx, s.DB.Read, `SELECT * FROM sessions WHERE id = $1`, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	fixSession(rows[0])
	return rows[0], nil
}

// ListSessions 按白名单列过滤（column 只允许 wallet_address / user_id）。
func (s *Store) ListSessions(ctx context.Context, column string, value any) ([]map[string]any, error) {
	var query string
	switch column {
	case "wallet_address":
		query = `SELECT * FROM sessions WHERE wallet_address = $1 ORDER BY created_at DESC`
	case "user_id":
		query = `SELECT * FROM sessions WHERE user_id = $1 ORDER BY created_at DESC`
	default:
		return nil, fmt.Errorf("不支持的过滤列: %s", column)
	}
	rows, err := queryMaps(ctx, s.DB.Read, query, value)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		fixSession(r)
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows, nil
}

// UpdateSessionStatus 更新状态；FINISHED 记 ended_at。
func (s *Store) UpdateSessionStatus(ctx context.Context, id int64, status string) (map[string]any, error) {
	var row map[string]any
	err := s.W.Submit(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`UPDATE sessions SET status = $1, ended_at = CASE WHEN $1 = 'FINISHED' THEN now() ELSE ended_at END
			 WHERE id = $2 RETURNING *`, status, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		list, err := scanRows(rows)
		if err != nil {
			return err
		}
		if len(list) > 0 {
			row = list[0]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if row != nil {
		fixSession(row)
	}
	return row, nil
}

// DeleteSessionCascade 事务化级联删除（隐私 TC-11：不可恢复、无残留）。
// 支付订单是财务审计记录，不随会话删除（与 TS deleteSessionCascade 对齐）。
func (s *Store) DeleteSessionCascade(ctx context.Context, id int64) error {
	return s.W.Submit(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"events", "reports", "visual_features", "transcripts"} {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE session_id = $1`, table), id); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = $1`, id)
		return err
	})
}

// ---- transcripts ----

func (s *Store) InsertMessage(ctx context.Context, sessionID int64, speaker, speakerType, speakerID, speakerName, message string, round int64, startMs, endMs, confidence *float64, segmentID *string) (map[string]any, error) {
	var row map[string]any
	err := s.W.Submit(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`INSERT INTO transcripts (session_id, speaker, speaker_type, speaker_id, speaker_name, message, round, start_ms, end_ms, confidence, stepfun_segment_id)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING *`,
			sessionID, speaker, speakerType, speakerID, speakerName, message, round, startMs, endMs, confidence, segmentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		list, err := scanRows(rows)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return fmt.Errorf("转写插入后读取失败")
		}
		row = list[0]
		return nil
	})
	return row, err
}

func (s *Store) ListMessages(ctx context.Context, sessionID int64) ([]map[string]any, error) {
	rows, err := queryMaps(ctx, s.DB.Read, `SELECT * FROM transcripts WHERE session_id = $1 ORDER BY created_at ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows, nil
}

// ---- events ----

// InsertEvents 批量入库（单事务）；返回插入行数。
func (s *Store) InsertEvents(ctx context.Context, sessionID int64, rows [][]any) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	err := s.W.Submit(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx,
			`INSERT INTO events (session_id, event_type, actor, target, timestamp_ms, metadata) VALUES ($1, $2, $3, $4, $5, $6::jsonb)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, r := range rows {
			if _, err := stmt.ExecContext(ctx, r...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) ListEvents(ctx context.Context, sessionID int64) ([]map[string]any, error) {
	rows, err := queryMaps(ctx, s.DB.Read, `SELECT * FROM events WHERE session_id = $1 ORDER BY timestamp_ms ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		parseJSONFields(r, "metadata")
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows, nil
}

// ---- visual_features ----

func (s *Store) InsertVisual(ctx context.Context, rows [][]any) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	err := s.W.Submit(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx,
			`INSERT INTO visual_features (session_id, timestamp_ms, eye_contact, emotion, head_pose, engagement) VALUES ($1, $2, $3, $4, $5::jsonb, $6)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, r := range rows {
			if _, err := stmt.ExecContext(ctx, r...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) ListVisual(ctx context.Context, sessionID int64) ([]map[string]any, error) {
	rows, err := queryMaps(ctx, s.DB.Read,
		`SELECT timestamp_ms, eye_contact, emotion, head_pose, engagement FROM visual_features WHERE session_id = $1 ORDER BY timestamp_ms ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		parseJSONFields(r, "head_pose")
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows, nil
}

// ---- reports ----

func (s *Store) InsertReport(ctx context.Context, sessionID int64, overallScore *float64, dimensionScores, evidencePool, suggestions string, timing *string, voiceShare *float64, structural, interruption *string) (map[string]any, error) {
	var row map[string]any
	err := s.W.Submit(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`INSERT INTO reports (session_id, overall_score, dimension_scores, evidence_pool, suggestions, timing, voice_share, structural_contribution, interruption_handling)
			 VALUES ($1, $2, $3::jsonb, $4::jsonb, $5::jsonb, $6, $7, $8, $9) RETURNING *`,
			sessionID, overallScore, dimensionScores, evidencePool, suggestions, timing, voiceShare, structural, interruption)
		if err != nil {
			return err
		}
		defer rows.Close()
		list, err := scanRows(rows)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return fmt.Errorf("报告插入后读取失败")
		}
		row = list[0]
		return nil
	})
	if err != nil {
		return nil, err
	}
	parseJSONFields(row, "dimension_scores", "evidence_pool", "suggestions")
	return row, nil
}

func (s *Store) LatestReport(ctx context.Context, sessionID int64) (map[string]any, error) {
	rows, err := queryMaps(ctx, s.DB.Read,
		`SELECT * FROM reports WHERE session_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, sessionID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	parseJSONFields(rows[0], "dimension_scores", "evidence_pool", "suggestions")
	return rows[0], nil
}

// ReplaceReport 幂等覆盖：先清旧报告再写入（重复触发 analyze 不追加多行）。
func (s *Store) ReplaceReport(ctx context.Context, sessionID int64, overallScore float64, dimensions, evidence, suggestions string) error {
	return s.W.Submit(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM reports WHERE session_id = $1`, sessionID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO reports (session_id, overall_score, dimension_scores, evidence_pool, suggestions)
			 VALUES ($1, $2, $3::jsonb, $4::jsonb, $5::jsonb)`,
			sessionID, overallScore, dimensions, evidence, suggestions)
		return err
	})
}

// ---- avatars ----

func (s *Store) DeleteAvatar(ctx context.Context, id any) error {
	return s.W.Submit(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM avatars WHERE id = $1`, id)
		return err
	})
}

// ---- 工具 ----

// StringOf 从行 map 取字符串列（NULL → ""）。
func StringOf(row map[string]any, key string) string {
	if v, ok := row[key].(string); ok {
		return v
	}
	return ""
}

// JSONOf 把任意值序列化为 JSON 文本（nil → "null"）。
func JSONOf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(raw)
}

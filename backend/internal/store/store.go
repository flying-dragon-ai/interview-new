// Package store 是数据访问层：读走 ReadDB，写走组提交器（单写协程批量事务）。
// 行以 map[string]any 返回，JSON 形状与 PG 时代 SELECT * 完全一致
// （JSONB 列解析回对象、BOOLEAN 列转回 bool），前端零改动。
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"interview/backend/internal/db"
	"interview/backend/internal/writer"
)

type Store struct {
	DB *db.DB
	W  *writer.Writer
}

func New(d *db.DB, w *writer.Writer) *Store { return &Store{DB: d, W: w} }

// ---- 通用行扫描 ----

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
			v := vals[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			row[c] = v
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

// parseJSONFields 把 TEXT 存储的 JSON 列解析回对象（对齐 PG JSONB 行为）。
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

func boolFields(row map[string]any, fields ...string) {
	for _, f := range fields {
		switch v := row[f].(type) {
		case int64:
			row[f] = v != 0
		case float64:
			row[f] = v != 0
		}
	}
}

func fixSession(row map[string]any) {
	parseJSONFields(row, "roles")
	boolFields(row, "voice_enabled", "camera_enabled")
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
		res, err := tx.ExecContext(ctx,
			`INSERT INTO sessions (company, job_title, topic, topic_type, roles, voice_enabled, camera_enabled, status, user_id, wallet_address, format, started_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 'DISCUSSING', ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))`,
			in.Company, in.JobTitle, in.Topic, in.TopicType, string(rolesJSON),
			in.VoiceEnabled, in.CameraEnabled, in.UserID, in.WalletAddress, in.Format)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT * FROM sessions WHERE id = ?`, id)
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
	rows, err := queryMaps(ctx, s.DB.Read, `SELECT * FROM sessions WHERE id = ?`, id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	fixSession(rows[0])
	return rows[0], nil
}

func (s *Store) ListSessions(ctx context.Context, column string, value any) ([]map[string]any, error) {
	rows, err := queryMaps(ctx, s.DB.Read,
		fmt.Sprintf(`SELECT * FROM sessions WHERE %s = ? ORDER BY created_at DESC`, column), value)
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
			`UPDATE sessions SET status = ?, ended_at = CASE WHEN ? = 'FINISHED' THEN strftime('%Y-%m-%dT%H:%M:%fZ','now') ELSE ended_at END
			 WHERE id = ? RETURNING *`, status, status, id)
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
func (s *Store) DeleteSessionCascade(ctx context.Context, id int64) error {
	return s.W.Submit(ctx, func(tx *sql.Tx) error {
		// 与 TS deleteSessionCascade 对齐：支付订单是财务审计记录，不随会话删除。
		for _, table := range []string{"events", "reports", "visual_features", "transcripts"} {
			col := "session_id"
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = ?`, table, col), id); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
		return err
	})
}

// ---- transcripts ----

func (s *Store) InsertMessage(ctx context.Context, sessionID int64, speaker, speakerType, speakerID, speakerName, message string, round int64, startMs, endMs, confidence *float64, segmentID *string) (map[string]any, error) {
	var row map[string]any
	err := s.W.Submit(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`INSERT INTO transcripts (session_id, speaker, speaker_type, speaker_id, speaker_name, message, round, start_ms, end_ms, confidence, stepfun_segment_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *`,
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
	rows, err := queryMaps(ctx, s.DB.Read, `SELECT * FROM transcripts WHERE session_id = ? ORDER BY created_at ASC`, sessionID)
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
			`INSERT INTO events (session_id, event_type, actor, target, timestamp_ms, metadata) VALUES (?, ?, ?, ?, ?, ?)`)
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
	rows, err := queryMaps(ctx, s.DB.Read, `SELECT * FROM events WHERE session_id = ? ORDER BY timestamp_ms ASC`, sessionID)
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
			`INSERT INTO visual_features (session_id, timestamp_ms, eye_contact, emotion, head_pose, engagement) VALUES (?, ?, ?, ?, ?, ?)`)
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
		`SELECT timestamp_ms, eye_contact, emotion, head_pose, engagement FROM visual_features WHERE session_id = ? ORDER BY timestamp_ms ASC`, sessionID)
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
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *`,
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
		`SELECT * FROM reports WHERE session_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`, sessionID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	parseJSONFields(rows[0], "dimension_scores", "evidence_pool", "suggestions")
	return rows[0], nil
}

// ReplaceReport 幂等覆盖：先清旧报告再写入（重复触发 analyze 不追加多行）。
func (s *Store) ReplaceReport(ctx context.Context, sessionID int64, overallScore float64, dimensions, evidence, suggestions string) error {
	return s.W.Submit(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM reports WHERE session_id = ?`, sessionID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO reports (session_id, overall_score, dimension_scores, evidence_pool, suggestions) VALUES (?, ?, ?, ?, ?)`,
			sessionID, overallScore, dimensions, evidence, suggestions)
		return err
	})
}

// ---- avatars ----

func (s *Store) DeleteAvatar(ctx context.Context, id any) error {
	return s.W.Submit(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM avatars WHERE id = ?`, id)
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

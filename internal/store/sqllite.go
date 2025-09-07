package store

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type sqliteStore struct{ db *sql.DB }

func NewSQLite(dsn string) (Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	st := &sqliteStore{db: db}
	if err := st.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

func (s *sqliteStore) DB() *sql.DB { return s.db }

func (s *sqliteStore) Close() error { return s.db.Close() }

func (s *sqliteStore) migrate() error {
	ddl := `
CREATE TABLE IF NOT EXISTS decisions (
	actor_id TEXT NOT NULL,
	recipient_id TEXT NOT NULL,
	liked INTEGER NOT NULL, -- 0/1
	unix_ts INTEGER NOT NULL,
	PRIMARY KEY(actor_id, recipient_id)
);
-- Index to count and list fast for a recipient
CREATE INDEX IF NOT EXISTS idx_recipient_liked_ts ON decisions (recipient_id, liked, unix_ts DESC, actor_id ASC);
-- Index to check reciprocity quickly
CREATE INDEX IF NOT EXISTS idx_actor_recipient_liked ON decisions (recipient_id, actor_id, liked);
`
	_, err := s.db.Exec(ddl)
	return err
}

func (s *sqliteStore) PutDecision(ctx context.Context, actorID, recipientID string, liked bool, unixTs int64) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO decisions(actor_id, recipient_id, liked, unix_ts)
VALUES(?, ?, ?, ?)
ON CONFLICT(actor_id, recipient_id) DO UPDATE SET liked=excluded.liked, unix_ts=excluded.unix_ts
`, actorID, recipientID, boolToInt(liked), unixTs)
	return err
}

func (s *sqliteStore) IsMutualLike(ctx context.Context, a, b string) (bool, error) {
	var cnt int
	err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM decisions da
JOIN decisions db ON db.actor_id = da.recipient_id AND db.recipient_id = da.actor_id
WHERE da.actor_id = ? AND da.recipient_id = ? AND da.liked = 1 AND db.liked = 1
`, a, b).Scan(&cnt)
	return cnt > 0, err
}

func (s *sqliteStore) CountLikedYou(ctx context.Context, recipientID string) (int64, error) {
	var c int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM decisions WHERE recipient_id = ? AND liked = 1`, recipientID).Scan(&c)
	return c, err
}

func (s *sqliteStore) ListLikedYou(ctx context.Context, recipientID string, limit int, cur *Cursor) ([]LikerRow, *Cursor, error) {
	query := `
SELECT actor_id, unix_ts
FROM decisions
WHERE recipient_id = ? AND liked = 1
%s
ORDER BY unix_ts DESC, actor_id ASC
LIMIT ?
`
	var cond string
	args := []any{recipientID}
	if cur != nil {
		cond = "AND (unix_ts < ? OR (unix_ts = ? AND actor_id > ?))"
		args = append(args, cur.UnixTs, cur.UnixTs, cur.ActorID)
	}
	args = append(args, limit+1)
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(query, cond), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	list := make([]LikerRow, 0, limit+1)
	for rows.Next() {
		var r LikerRow
		if err := rows.Scan(&r.ActorID, &r.UnixTs); err != nil {
			return nil, nil, err
		}
		list = append(list, r)
	}
	var next *Cursor
	if len(list) > limit {
		next = &Cursor{UnixTs: list[limit].UnixTs, ActorID: list[limit].ActorID}
		list = list[:limit]
	}
	return list, next, rows.Err()
}

func (s *sqliteStore) ListNewLikedYou(ctx context.Context, recipientID string, limit int, cur *Cursor) ([]LikerRow, *Cursor, error) {
	query := `
SELECT d.actor_id, d.unix_ts
FROM decisions d
LEFT JOIN decisions back ON back.actor_id = d.recipient_id AND back.recipient_id = d.actor_id AND back.liked = 1
WHERE d.recipient_id = ? AND d.liked = 1 AND back.actor_id IS NULL
%s
ORDER BY d.unix_ts DESC, d.actor_id ASC
LIMIT ?
`
	var cond string
	args := []any{recipientID}
	if cur != nil {
		cond = "AND (d.unix_ts < ? OR (d.unix_ts = ? AND d.actor_id > ?))"
		args = append(args, cur.UnixTs, cur.UnixTs, cur.ActorID)
	}
	args = append(args, limit+1)
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(query, cond), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	list := make([]LikerRow, 0, limit+1)
	for rows.Next() {
		var r LikerRow
		if err := rows.Scan(&r.ActorID, &r.UnixTs); err != nil {
			return nil, nil, err
		}
		list = append(list, r)
	}
	var next *Cursor
	if len(list) > limit {
		next = &Cursor{UnixTs: list[limit].UnixTs, ActorID: list[limit].ActorID}
		list = list[:limit]
	}
	return list, next, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

package store

import (
	"context"
	"database/sql"
)

type LikerRow struct {
	ActorID string
	UnixTs  int64
}

type Cursor struct {
	UnixTs  int64
	ActorID string
}

type Store interface {
	Close() error
	PutDecision(ctx context.Context, actorID, recipientID string, liked bool, unixTs int64) error
	IsMutualLike(ctx context.Context, a, b string) (bool, error)
	ListLikedYou(ctx context.Context, recipientID string, limit int, cursor *Cursor) ([]LikerRow, *Cursor, error)
	ListNewLikedYou(ctx context.Context, recipientID string, limit int, cursor *Cursor) ([]LikerRow, *Cursor, error)
	CountLikedYou(ctx context.Context, recipientID string) (int64, error)
	DB() *sql.DB
}

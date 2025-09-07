package store

import (
	"context"
	"testing"
	"time"
)

func newTestStore(t *testing.T) Store {
	t.Helper()
	st, err := NewSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestPutAndCount(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	ctx := context.Background()

	_ = st.PutDecision(ctx, "a", "b", true, time.Now().Unix())
	_ = st.PutDecision(ctx, "c", "b", false, time.Now().Unix())
	_ = st.PutDecision(ctx, "d", "b", true, time.Now().Unix())

	c, err := st.CountLikedYou(ctx, "b")
	if err != nil {
		t.Fatal(err)
	}
	if c != 2 {
		t.Fatalf("expected 2, got %d", c)
	}
}

func TestOverwriteDecision(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	ctx := context.Background()
	now := time.Now().Unix()

	if err := st.PutDecision(ctx, "a", "b", true, now); err != nil {
		t.Fatal(err)
	}
	if err := st.PutDecision(ctx, "a", "b", false, now+10); err != nil {
		t.Fatal(err)
	}
	c, _ := st.CountLikedYou(ctx, "b")
	if c != 0 {
		t.Fatalf("expected 0 likes after overwrite, got %d", c)
	}
}

func TestMutualLikes(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	ctx := context.Background()
	now := time.Now().Unix()
	_ = st.PutDecision(ctx, "a", "b", true, now)
	_ = st.PutDecision(ctx, "b", "a", true, now+1)
	mut, err := st.IsMutualLike(ctx, "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	if !mut {
		t.Fatalf("expected mutual like")
	}
}

func TestListNewLikedYou(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()
	now := time.Now().Unix()
	_ = st.PutDecision(ctx, "x1", "u", true, now)
	_ = st.PutDecision(ctx, "x2", "u", true, now+1)
	_ = st.PutDecision(ctx, "x3", "u", true, now+2)

	_ = st.PutDecision(ctx, "u", "x2", true, now+3)

	rows, _, err := st.ListNewLikedYou(ctx, "u", 50, nil) // <-- fixed
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 new likers, got %d", len(rows))
	}
}

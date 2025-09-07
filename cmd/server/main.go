package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	explore "muzz-explore/github.com/muzzapp/muzz-explore/proto"
	"muzz-explore/internal/store"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const (
	defaultAddr   = ":50051"
	defaultDBPath = ":memory:"
	pageSize      = 50
)

type server struct {
	explore.UnimplementedExploreServiceServer
	st store.Store
}

type pageToken struct {
	LastTS    int64  `json:"last_ts"`
	LastActor string `json:"last_actor"`
}

func encodeToken(pt *pageToken) string {
	if pt == nil {
		return ""
	}
	b, _ := json.Marshal(pt)
	return base64.RawURLEncoding.EncodeToString(b)
}
func decodeToken(s string) (*pageToken, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var pt pageToken
	if err := json.Unmarshal(b, &pt); err != nil {
		return nil, err
	}
	return &pt, nil
}

func (s *server) ListLikedYou(ctx context.Context, req *explore.ListLikedYouRequest) (*explore.ListLikedYouResponse, error) {
	if req.GetRecipientUserId() == "" {
		return nil, fmt.Errorf("recipient_user_id required")
	}
	var pt *pageToken
	if tok := req.GetPaginationToken(); tok != "" {
		var err error
		pt, err = decodeToken(tok)
		if err != nil {
			return nil, fmt.Errorf("invalid pagination_token: %w", err)
		}
	}
	rows, next, err := s.st.ListLikedYou(ctx, req.GetRecipientUserId(), pageSize, func() *store.Cursor {
		if pt == nil {
			return nil
		}
		return &store.Cursor{UnixTs: pt.LastTS, ActorID: pt.LastActor}
	}())
	if err != nil {
		return nil, err
	}
	resp := &explore.ListLikedYouResponse{}
	for _, r := range rows {
		resp.Likers = append(resp.Likers, &explore.ListLikedYouResponse_Liker{ActorId: r.ActorID, UnixTimestamp: uint64(r.UnixTs)})
	}
	if next != nil {
		resp.NextPaginationToken = new(string)
		*resp.NextPaginationToken = encodeToken(&pageToken{LastTS: next.UnixTs, LastActor: next.ActorID})
	}
	return resp, nil
}

func (s *server) ListNewLikedYou(ctx context.Context, req *explore.ListLikedYouRequest) (*explore.ListLikedYouResponse, error) {
	if req.GetRecipientUserId() == "" {
		return nil, fmt.Errorf("recipient_user_id required")
	}
	var pt *pageToken
	if tok := req.GetPaginationToken(); tok != "" {
		var err error
		pt, err = decodeToken(tok)
		if err != nil {
			return nil, fmt.Errorf("invalid pagination_token: %w", err)
		}
	}
	rows, next, err := s.st.ListNewLikedYou(ctx, req.GetRecipientUserId(), pageSize, func() *store.Cursor {
		if pt == nil {
			return nil
		}
		return &store.Cursor{UnixTs: pt.LastTS, ActorID: pt.LastActor}
	}())
	if err != nil {
		return nil, err
	}
	resp := &explore.ListLikedYouResponse{}
	for _, r := range rows {
		resp.Likers = append(resp.Likers, &explore.ListLikedYouResponse_Liker{ActorId: r.ActorID, UnixTimestamp: uint64(r.UnixTs)})
	}
	if next != nil {
		resp.NextPaginationToken = new(string)
		*resp.NextPaginationToken = encodeToken(&pageToken{LastTS: next.UnixTs, LastActor: next.ActorID})
	}
	return resp, nil
}

func (s *server) CountLikedYou(ctx context.Context, req *explore.CountLikedYouRequest) (*explore.CountLikedYouResponse, error) {
	if req.GetRecipientUserId() == "" {
		return nil, fmt.Errorf("recipient_user_id required")
	}
	c, err := s.st.CountLikedYou(ctx, req.GetRecipientUserId())
	if err != nil {
		return nil, err
	}
	return &explore.CountLikedYouResponse{Count: uint64(c)}, nil
}

func (s *server) PutDecision(ctx context.Context, req *explore.PutDecisionRequest) (*explore.PutDecisionResponse, error) {
	if req.GetActorUserId() == "" || req.GetRecipientUserId() == "" {
		return nil, errors.New("actor_user_id and recipient_user_id required")
	}
	if req.GetActorUserId() == req.GetRecipientUserId() {
		return nil, errors.New("actor and recipient must differ")
	}
	when := time.Now().Unix()
	if err := s.st.PutDecision(ctx, req.GetActorUserId(), req.GetRecipientUserId(), req.GetLikedRecipient(), when); err != nil {
		return nil, err
	}
	mutual, err := s.st.IsMutualLike(ctx, req.GetActorUserId(), req.GetRecipientUserId())
	if err != nil {
		return nil, err
	}
	return &explore.PutDecisionResponse{MutualLikes: mutual}, nil
}

func main() {
	addr := getenv("GRPC_ADDR", defaultAddr)
	dsn := getenv("DB_DSN", defaultDBPath)

	st, err := store.NewSQLite(dsn)
	if err != nil {
		log.Fatalf("store init: %v", err)
	}
	defer st.Close()

	grpcServer := grpc.NewServer()
	explore.RegisterExploreServiceServer(grpcServer, &server{st: st})
	reflection.Register(grpcServer)

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	go func() {
		log.Printf("Explore gRPC listening on %s (DB %s)", addr, dsn)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("serve: %v", err)
		}
	}()

	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM)
	<-c
	log.Println("shutting down...")
	grpcServer.GracefulStop()
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

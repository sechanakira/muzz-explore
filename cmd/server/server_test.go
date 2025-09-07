package main

import (
	"context"
	"google.golang.org/grpc/credentials/insecure"
	"muzz-explore/internal/store"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	explore "muzz-explore/github.com/muzzapp/muzz-explore/proto"
)

const bufSize = 1024 * 1024

func dialer(s explore.ExploreServiceServer) func(context.Context, string) (net.Conn, error) {
	lis := bufconn.Listen(bufSize)
	grpcServer := grpc.NewServer()
	explore.RegisterExploreServiceServer(grpcServer, s)
	go func() { _ = grpcServer.Serve(lis) }()
	return func(ctx context.Context, s string) (net.Conn, error) { return lis.Dial() }
}

func TestPutAndList(t *testing.T) {
	st, _ := store.NewSQLite(":memory:")
	defer st.Close()
	s := &server{st: st}

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(dialer(s)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := explore.NewExploreServiceClient(conn)

	_, err = client.PutDecision(context.Background(), &explore.PutDecisionRequest{ActorUserId: "a1", RecipientUserId: "u", LikedRecipient: true})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	_, _ = client.PutDecision(context.Background(), &explore.PutDecisionRequest{ActorUserId: "a2", RecipientUserId: "u", LikedRecipient: true})

	cnt, err := client.CountLikedYou(context.Background(), &explore.CountLikedYouRequest{RecipientUserId: "u"})
	if err != nil {
		t.Fatal(err)
	}
	if cnt.GetCount() != 2 {
		t.Fatalf("want 2, got %d", cnt.GetCount())
	}

	lst, err := client.ListLikedYou(context.Background(), &explore.ListLikedYouRequest{RecipientUserId: "u"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lst.GetLikers()) != 2 {
		t.Fatalf("want 2 likers, got %d", len(lst.GetLikers()))
	}
}

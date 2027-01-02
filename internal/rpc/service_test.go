package rpc

import (
	"context"
	"database/sql"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/ghanapayeng/PymGrid/internal/capacity"
)

type memory struct{}

const uuid = "aaaa1111-1234-1234-1234-123456789012"

func (memory) Register(context.Context, string, capacity.Offer) (string, error) { return uuid, nil }

func (memory) Heartbeat(_ context.Context, id string, _ capacity.Offer) error {
	if id != uuid {
		return sql.ErrNoRows
	}
	return nil
}

func TestWorkerRPC(t *testing.T) {
	token := strings.Repeat("x", 64)
	l := bufconn.Listen(1 << 20)
	s := NewServer(memory{}, token)
	go s.Serve(l)
	defer s.Stop()
	c, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	client := NewWorkersClient(c)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := &RegisterRequest{Name: "worker-1"}
	if _, err := client.Register(ctx, req); status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	if _, err := client.Register(ctx, &RegisterRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	bad := metadata.AppendToOutgoingContext(ctx, capacity.Header, "1,2,-1,4")
	if _, err := client.Register(bad, req); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	r, err := client.Register(ctx, req)
	if err != nil || r.GetWorkerId() != uuid {
		t.Fatal(r, err)
	}
	if _, err = client.Heartbeat(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Heartbeat(ctx, &Registration{WorkerId: "bbbb" + uuid[4:]}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
}

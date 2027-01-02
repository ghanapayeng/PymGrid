package main

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ghanapayeng/PymGrid/internal/rpc"
)

type fakeClient struct {
	registrations, beats int
	cancel               context.CancelFunc
}

func (f *fakeClient) Register(context.Context, *rpc.RegisterRequest, ...grpc.CallOption) (*rpc.Registration, error) {
	f.registrations++
	if f.registrations == 1 {
		return nil, status.Error(codes.Unavailable, "not started")
	}
	return &rpc.Registration{WorkerId: "stable"}, nil
}

func (f *fakeClient) Heartbeat(context.Context, *rpc.Registration, ...grpc.CallOption) (*rpc.Ack, error) {
	f.beats++
	if f.beats == 1 {
		return nil, status.Error(codes.NotFound, "expired")
	}
	f.cancel()
	return &rpc.Ack{}, nil
}

func TestReconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c := &fakeClient{cancel: cancel}
	if err := maintain(ctx, c, "one", time.Millisecond); err != nil || c.registrations != 3 || c.beats != 2 {
		t.Fatalf("registrations=%d beats=%d err=%v", c.registrations, c.beats, err)
	}
}

package rpc

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Registry interface {
	Register(context.Context, string) (string, error)
	Heartbeat(context.Context, string) error
}
type service struct {
	UnimplementedWorkersServer
	store Registry
}

var namePattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$")
var idPattern = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

// NewServer is for loopback only. The shared controller token identifies trusted local clients.
func NewServer(store Registry, token string) *grpc.Server {
	s := grpc.NewServer(grpc.MaxRecvMsgSize(4096), grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		values := metadata.ValueFromIncomingContext(ctx, "authorization")
		if len(token) < 32 || len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), []byte("Bearer "+token)) != 1 {
			return nil, status.Error(codes.Unauthenticated, "invalid token")
		}
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		return next(ctx, req)
	}))
	RegisterWorkersServer(s, service{store: store})
	return s
}

func (s service) Register(ctx context.Context, r *RegisterRequest) (*Registration, error) {
	if !namePattern.MatchString(r.GetName()) {
		return nil, status.Error(codes.InvalidArgument, "invalid worker name")
	}
	id, err := s.store.Register(ctx, r.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, status.Error(codes.FailedPrecondition, "worker draining")
	}
	if err != nil {
		return nil, status.Error(codes.Unavailable, "registration unavailable")
	}
	return &Registration{WorkerId: id}, nil
}
func (s service) Heartbeat(ctx context.Context, r *Registration) (*Ack, error) {
	if !idPattern.MatchString(r.GetWorkerId()) {
		return nil, status.Error(codes.InvalidArgument, "invalid worker id")
	}
	err := s.store.Heartbeat(ctx, r.WorkerId)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "register again")
	}
	if err != nil {
		return nil, status.Error(codes.Unavailable, "heartbeat unavailable")
	}
	return &Ack{}, nil
}

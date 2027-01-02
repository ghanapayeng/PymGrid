package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/ghanapayeng/PymGrid/internal/capacity"
	"github.com/ghanapayeng/PymGrid/internal/pipeline"
	"github.com/ghanapayeng/PymGrid/internal/registry"
	"github.com/ghanapayeng/PymGrid/internal/rpc"
)

func run(name string) error {
	token := os.Getenv("PYMGRID_API_TOKEN")
	if len(token) < 32 {
		return errors.New("missing or invalid PYMGRID_API_TOKEN")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := grpc.NewClient("127.0.0.1:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	return maintain(ctx, rpc.NewWorkersClient(conn), name, registry.Interval)
}

func maintain(ctx context.Context, c rpc.WorkersClient, name string, interval time.Duration) error {
	limits, err := capacity.Limits()
	if err != nil {
		return err
	}
	var working string
	var registration *rpc.Registration
	for ctx.Err() == nil {
		available, err := capacity.Measure()
		if err != nil {
			return err
		}
		call, cancel := context.WithTimeout(ctx, 3*time.Second)
		call = metadata.AppendToOutgoingContext(call, capacity.Header, available.Report(limits))
		if registration == nil {
			registration, err = c.Register(call, &rpc.RegisterRequest{Name: name})
			if err == nil {
				if working == "" && os.Getenv("PYMGRID_PIPELINE") == "1" {
					working = registration.GetWorkerId()
					go pipeline.Work(ctx, os.Getenv("PYMGRID_API_TOKEN"), working)
				}
				log.Printf("%s registered id=%s", name, registration.GetWorkerId())
			}
		} else {
			_, err = c.Heartbeat(call, registration)
			if err == nil {
				log.Printf("%s heartbeat acknowledged", name)
			}
		}
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			switch status.Code(err) {
			case codes.Unauthenticated, codes.PermissionDenied, codes.InvalidArgument, codes.FailedPrecondition:
				return err
			}
			registration = nil
			log.Printf("%s: %v; retrying registration", name, err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
	return nil
}

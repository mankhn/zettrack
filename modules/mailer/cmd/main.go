package main

import (
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	config "github.com/mankhn/subx/modules/mailer/config"
	grpcservice "github.com/mankhn/subx/modules/mailer/internal"
	pb "github.com/mankhn/subx/modules/mailer/proto/gen"
)

func main() {
	cfg := config.Load()

	service := grpcservice.NewMailerGRPCService(cfg)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// gRPC transport server
	s := grpc.NewServer()
	pb.RegisterMailerServiceServer(s, service)
	reflection.Register(s)

	log.Printf("Mailer gRPC server listening on port %d", cfg.Port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

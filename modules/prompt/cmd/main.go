package main

import (
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	config "github.com/mankhn/zettrack/modules/prompt/config"
	grpcservice "github.com/mankhn/zettrack/modules/prompt/internal"
	pb "github.com/mankhn/zettrack/modules/prompt/proto/gen"
)

func main() {
	cfg := config.Load()

	service := grpcservice.NewGRPCServer(cfg)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer(
		grpc.MaxRecvMsgSize(16 * 1024 * 1024), // 16 MB – HTML payloads can be large
	)
	pb.RegisterPromptServiceServer(s, service)
	reflection.Register(s)

	log.Printf("Prompt gRPC server listening on port %d", cfg.Port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

package main

import (
	"fmt"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	config "github.com/mankhn/zettrack/modules/extractor/config"
	grpcservice "github.com/mankhn/zettrack/modules/extractor/internal"
	pb "github.com/mankhn/zettrack/modules/extractor/proto/gen"
)

func main() {
	cfg := config.Load()

	service := grpcservice.NewGRPCServer(cfg)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// gRPC transport server
	s := grpc.NewServer()
	pb.RegisterExtractorServiceServer(s, service)
	reflection.Register(s)

	log.Printf("Mailer gRPC server listening on port %d", cfg.Port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

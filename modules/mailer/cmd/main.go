package main

import (
	"fmt"
	"log"
	"net"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	mailer "github.com/mankhn/subx/modules/mailer/internal"
	pb "github.com/mankhn/subx/modules/mailer/proto/gen"
)

type AppConfig struct {
	Port int `envconfig:"PORT" default:"50051"`

	Host     string `envconfig:"SMTP_HOST" required:"true"`
	Username string `envconfig:"SMTP_USERNAME" required:"true"`
	Password string `envconfig:"SMTP_PASSWORD" required:"true"`
}

func main() {
	_ = godotenv.Load()

	var cfg AppConfig
	if err := envconfig.Process("SUBX_MAILER", &cfg); err != nil {
		log.Fatalf("Failed to process env var: %v", err)
	}

	mailerConfig := mailer.Config{
		Host:     cfg.Host,
		Username: cfg.Username,
		Password: cfg.Password,
	}

	mailerService, err := mailer.New(mailerConfig)
	if err != nil {
		log.Fatalf("Failed to initialize mailer service: %v", err)
	}

	grpcServer := mailer.NewGRPCServer(mailerService)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer()
	pb.RegisterMailerServiceServer(s, grpcServer)
	reflection.Register(s)

	log.Printf("Mailer gRPC server listening on port %d", cfg.Port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

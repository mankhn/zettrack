package prompt

import (
	"context"
	"fmt"
	"log"

	"github.com/mankhn/zettrack/modules/prompt/config"
	"github.com/mankhn/zettrack/modules/prompt/pkg/ai"
	pb "github.com/mankhn/zettrack/modules/prompt/proto/gen"
)

type GRPCServer struct {
	pb.UnimplementedPromptServiceServer
	provider ai.Provider
}

func NewGRPCServer(cfg *config.Config) *GRPCServer {
	provider := ai.NewChatGPTProvider(cfg.OpenAIKey)

	return &GRPCServer{
		provider: provider,
	}
}

func (s *GRPCServer) Process(ctx context.Context, req *pb.ProcessRequest) (*pb.ProcessResponse, error) {
	result, err := s.provider.Process(ctx, req.Text, req.PromptText)
	if err != nil {
		log.Printf("Process error: %v", err)
		return nil, fmt.Errorf("failed to process prompt: %w", err)
	}

	if result == nil {
		return &pb.ProcessResponse{}, nil
	}

	return &pb.ProcessResponse{
		Result: *result,
	}, nil
}

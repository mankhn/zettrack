package mailer

import (
	"context"
	"fmt"

	pb "github.com/mankhn/subx/modules/mailer/proto/gen"
)

type GRPCServer struct {
	pb.UnimplementedMailerServiceServer
	mailerService *MailService
}

func NewGRPCServer(mailerService *MailService) *GRPCServer {
	return &GRPCServer{
		mailerService: mailerService,
	}
}

func (s *GRPCServer) SendEmail(ctx context.Context, req *pb.SendEmailRequest) (*pb.SendEmailResponse, error) {
	emails := make([]EmailAddress, len(req.Emails))
	for i, e := range req.Emails {
		emails[i] = EmailAddress{
			Name:  e.Name,
			Email: e.Email,
			Type:  EmailType(e.Type),
		}
	}

	input := Input{
		Emails:   emails,
		Template: req.Template,
		Data:     req.Data,
	}

	if err := s.mailerService.Send(input); err != nil {
		return nil, fmt.Errorf("failed to send email: %w", err)
	}

	return &pb.SendEmailResponse{Success: true}, nil
}

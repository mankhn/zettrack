package mailer

import (
	"context"
	"fmt"
	"log"

	"github.com/mankhn/subx/modules/mailer/config"
	mailservice "github.com/mankhn/subx/modules/mailer/pkg/mailservice"
	pb "github.com/mankhn/subx/modules/mailer/proto/gen"
)

type MailerGRPCService struct {
	pb.UnimplementedMailerServiceServer
	mailerService *mailservice.MailService
}

func NewMailerGRPCService(cfg *config.Config) *MailerGRPCService {
	mailerService, err := mailservice.New(mailservice.Config{
		Host:     cfg.Host,
		Username: cfg.Username,
		Password: cfg.Password,
	})
	if err != nil {
		log.Fatalf("Failed to initialize mailer service: %v", err)
	}

	return &MailerGRPCService{
		mailerService: mailerService,
	}
}

func (s *MailerGRPCService) SendEmail(ctx context.Context, req *pb.SendEmailRequest) (*pb.SendEmailResponse, error) {
	emails := make([]mailservice.EmailAddress, len(req.Emails))
	for i, e := range req.Emails {
		emails[i] = mailservice.EmailAddress{
			Name:  e.Name,
			Email: e.Email,
			Type:  mailservice.EmailType(e.Type),
		}
	}

	input := mailservice.Input{
		Emails:   emails,
		Template: req.Template,
		Data:     req.Data,
	}

	if err := s.mailerService.Send(input); err != nil {
		return nil, fmt.Errorf("failed to send email: %w", err)
	}

	return &pb.SendEmailResponse{Success: true}, nil
}

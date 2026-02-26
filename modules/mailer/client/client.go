package mailer

import (
	"context"
	"fmt"

	pb "github.com/mankhn/subx/modules/mailer/proto/gen"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Client wraps the mailer gRPC client for convenient use by other modules.
type Client struct {
	conn    *grpc.ClientConn
	service pb.MailerServiceClient
}

// NewClient creates a new mailer gRPC client connected to the given address.
func NewClient(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("mailer: failed to connect to %s: %w", addr, err)
	}

	return &Client{
		conn:    conn,
		service: pb.NewMailerServiceClient(conn),
	}, nil
}

// SendEmail sends an email using the mailer service.
func (c *Client) SendEmail(ctx context.Context, template string, data map[string]string, emails ...EmailAddress) (*pb.SendEmailResponse, error) {
	pbEmails := make([]*pb.EmailAddress, len(emails))
	for i, e := range emails {
		pbEmails[i] = &pb.EmailAddress{
			Name:  e.Name,
			Email: e.Email,
			Type:  pb.EmailType(e.Type),
		}
	}

	return c.service.SendEmail(ctx, &pb.SendEmailRequest{
		Emails:   pbEmails,
		Template: template,
		Data:     data,
	})
}

// Close closes the underlying gRPC connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// EmailAddress represents an email recipient.
type EmailAddress struct {
	Name  string
	Email string
	Type  EmailType
}

// EmailType represents the type of email recipient.
type EmailType int

const (
	To  EmailType = 0
	CC  EmailType = 1
	BCC EmailType = 2
)

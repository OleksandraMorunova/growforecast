package support

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	mail "growforecast/internal/platform/email"
	"strings"
)

// Notification identifies a support event without exposing River to the support module.
type Notification struct {
	TicketID  int64  `json:"ticket_id"`
	MessageID int64  `json:"message_id,omitempty"`
	Event     string `json:"event"`
	Audience  string `json:"audience"`
}

// Dispatcher joins notification dispatch to the support transaction.
type Dispatcher interface {
	EnqueueSupportTx(context.Context, pgx.Tx, Notification) error
}
type RecipientDirectory interface {
	Recipients(context.Context, int64) ([]string, error)
}
type Service struct {
	Recipients RecipientDirectory
	DB         *pgxpool.Pool
	AppBaseURL string
}

func (w *Service) Message(ctx context.Context, a Notification) (mail.Message, error) {
	var subject, status, nursery, customer, customerEmail string
	err := w.DB.QueryRow(ctx, `SELECT t.subject,t.status,n.name,u.name,u.email FROM support_tickets t JOIN nurseries n ON n.id=t.nursery_id JOIN users u ON u.id=t.created_by_user_id WHERE t.id=$1`, a.TicketID).Scan(&subject, &status, &nursery, &customer, &customerEmail)
	if err != nil {
		return mail.Message{}, fmt.Errorf("load support ticket: %w", err)
	}
	linkCustomer := fmt.Sprintf("%s/app/support/%d", w.AppBaseURL, a.TicketID)
	linkOps := fmt.Sprintf("%s/ops/support/%d", w.AppBaseURL, a.TicketID)
	if a.Audience == "customer" {
		body := fmt.Sprintf("Ticket #GF-%d\n%s\nStatus: %s\n\n%s", a.TicketID, subject, strings.ReplaceAll(status, "_", " "), linkCustomer)
		if a.Event == "ticket_created" {
			body = fmt.Sprintf("Hi %s,\n\nWe've received your support request %q.\n\n%s\n\nGrowForecast Support", customer, subject, body)
		}
		if a.MessageID != 0 {
			var reply string
			if e := w.DB.QueryRow(ctx, `SELECT body FROM support_messages WHERE id=$1 AND ticket_id=$2`, a.MessageID, a.TicketID).Scan(&reply); e != nil {
				return mail.Message{}, e
			}
			body = reply + "\n\n" + body
		}
		return mail.Message{To: []string{customerEmail}, Subject: fmt.Sprintf("GrowForecast Support: GF-%d %s", a.TicketID, subject), Text: body}, nil
	}
	to, err := w.Recipients.Recipients(ctx, a.TicketID)
	if err != nil {
		return mail.Message{}, err
	}

	if len(to) == 0 {
		return mail.Message{}, fmt.Errorf("no active Ops recipient")
	}
	return mail.Message{To: to, Subject: fmt.Sprintf("Support GF-%d: %s", a.TicketID, subject), Text: fmt.Sprintf("Nursery: %s\nCustomer: %s <%s>\nEvent: %s\n\n%s", nursery, customer, customerEmail, a.Event, linkOps)}, nil
}

package transport

import (
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	opsaudit "growforecast/internal/modules/ops/audit"
	opsauth "growforecast/internal/modules/ops/auth"
	"growforecast/internal/modules/support"
	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	DB   *pgxpool.Pool
	Jobs support.Dispatcher
}

type ticketInput struct{ Subject, Category, Message string }

func (s *Handler) SupportCollection(w http.ResponseWriter, r *http.Request) {
	p := appauth.Current(r)
	if r.Method == http.MethodGet {
		_, _ = s.DB.Exec(r.Context(), `UPDATE support_tickets SET archived_at=now() WHERE nursery_id=$1 AND archived_at IS NULL AND status IN ('resolved','closed') AND COALESCE(closed_at,resolved_at,updated_at)<now()-interval '1 month'`, p.Nursery.ID)
		archived := r.URL.Query().Get("archived") == "true"
		rows, err := s.DB.Query(r.Context(), `SELECT id,subject,category,status,priority,created_at,updated_at,archived_at FROM support_tickets WHERE nursery_id=$1 AND (($2 AND archived_at IS NOT NULL) OR (NOT $2 AND archived_at IS NULL)) ORDER BY updated_at DESC`, p.Nursery.ID, archived)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id int64
			var subject, category, status, priority string
			var created, updated time.Time
			var archivedAt *time.Time
			_ = rows.Scan(&id, &subject, &category, &status, &priority, &created, &updated, &archivedAt)
			items = append(items, map[string]any{"id": id, "reference": fmt.Sprintf("GF-%d", id), "subject": subject, "category": category, "status": status, "priority": priority, "created_at": created, "updated_at": updated, "archived_at": archivedAt})
		}
		httpx.WriteJSON(w, 200, items)
		return
	}
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	var in ticketInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)
	validCategory := map[string]bool{"general": true, "billing": true, "account": true, "forecast": true, "data": true, "bug": true, "feature_request": true}
	fields := map[string]string{}
	if len(in.Subject) < 3 || len(in.Subject) > 160 {
		fields["subject"] = "Subject must contain 3 to 160 characters"
	}
	if !validCategory[in.Category] {
		fields["category"] = "Choose a valid category"
	}
	if len(in.Message) < 3 || len(in.Message) > 10000 {
		fields["message"] = "Message must contain 3 to 10,000 characters"
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var id int64
	var messageID int64
	err = tx.QueryRow(r.Context(), `INSERT INTO support_tickets(nursery_id,created_by_user_id,subject,category) VALUES($1,$2,$3,$4) RETURNING id`, p.Nursery.ID, p.User.ID, in.Subject, in.Category).Scan(&id)
	if err == nil {
		err = tx.QueryRow(r.Context(), `INSERT INTO support_messages(ticket_id,author_type,user_id,body) VALUES($1,'customer',$2,$3) RETURNING id`, id, p.User.ID, in.Message).Scan(&messageID)
	}
	if err == nil {
		err = s.Jobs.EnqueueSupportTx(r.Context(), tx, support.Notification{TicketID: id, MessageID: messageID, Event: "ticket_created", Audience: "customer"})
	}
	if err == nil {
		err = s.Jobs.EnqueueSupportTx(r.Context(), tx, support.Notification{TicketID: id, MessageID: messageID, Event: "ticket_created", Audience: "ops"})
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, err)
		return
	}
	telemetry.Event(s.DB, r, appauth.NurseryID(r), appauth.Current(r).User.ID, "support_ticket_created", map[string]any{"ticket_id": id, "category": in.Category})
	httpx.WriteJSON(w, 201, map[string]any{"id": id, "reference": fmt.Sprintf("GF-%d", id)})
}

func (s *Handler) SupportItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := httpx.ParseIDPath(r.URL.Path, "/api/support/")
	if err != nil {
		httpx.NotFound(w)
		return
	}
	p := appauth.Current(r)
	if action == "archive" {
		if r.Method != http.MethodPut {
			httpx.MethodNotAllowed(w)
			return
		}
		var in struct {
			Archived bool `json:"archived"`
		}
		if !httpx.Decode(w, r, &in) {
			return
		}
		tag, err := s.DB.Exec(r.Context(), `UPDATE support_tickets SET archived_at=CASE WHEN $3 THEN now() ELSE NULL END WHERE id=$1 AND nursery_id=$2`, id, p.Nursery.ID, in.Archived)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			httpx.NotFound(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if action == "messages" {
		if r.Method != http.MethodPost {
			httpx.MethodNotAllowed(w)
			return
		}
		var in struct {
			Body string `json:"body"`
		}
		if !httpx.Decode(w, r, &in) {
			return
		}
		in.Body = strings.TrimSpace(in.Body)
		if len(in.Body) < 1 || len(in.Body) > 10000 {
			httpx.Validation(w, map[string]string{"body": "Message must contain 1 to 10,000 characters"})
			return
		}
		tx, err := s.DB.Begin(r.Context())
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer tx.Rollback(r.Context())
		var messageID int64
		err = tx.QueryRow(r.Context(), `WITH owned AS (UPDATE support_tickets SET status=CASE WHEN status IN ('resolved','waiting_for_customer') THEN 'in_progress' ELSE status END,updated_at=now(),resolved_at=CASE WHEN status='resolved' THEN NULL ELSE resolved_at END WHERE id=$1 AND nursery_id=$2 AND status<>'closed' RETURNING id) INSERT INTO support_messages(ticket_id,author_type,user_id,body) SELECT id,'customer',$3,$4 FROM owned RETURNING id`, id, p.Nursery.ID, p.User.ID, in.Body).Scan(&messageID)
		if err != nil {
			httpx.NotFound(w)
			return
		}
		if err = s.Jobs.EnqueueSupportTx(r.Context(), tx, support.Notification{TicketID: id, MessageID: messageID, Event: "customer_reply", Audience: "ops"}); err != nil {
			httpx.Internal(w, err)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, 201, map[string]any{"ok": true})
		return
	}
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	var ticket map[string]any
	var subject, category, status, priority string
	var created, updated time.Time
	var archivedAt *time.Time
	err = s.DB.QueryRow(r.Context(), `SELECT subject,category,status,priority,created_at,updated_at,archived_at FROM support_tickets WHERE id=$1 AND nursery_id=$2`, id, p.Nursery.ID).Scan(&subject, &category, &status, &priority, &created, &updated, &archivedAt)
	if err != nil {
		httpx.NotFound(w)
		return
	}
	ticket = map[string]any{"id": id, "reference": fmt.Sprintf("GF-%d", id), "subject": subject, "category": category, "status": status, "priority": priority, "created_at": created, "updated_at": updated, "archived_at": archivedAt}
	rows, err := s.DB.Query(r.Context(), `SELECT m.id,m.author_type,COALESCE(u.name,a.display_name,'GrowForecast Support'),m.body,m.created_at FROM support_messages m LEFT JOIN users u ON u.id=m.user_id LEFT JOIN ops_admins a ON a.id=m.admin_id WHERE m.ticket_id=$1 ORDER BY m.created_at`, id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	messages := []map[string]any{}
	for rows.Next() {
		var mid int64
		var authorType, author, body string
		var at time.Time
		_ = rows.Scan(&mid, &authorType, &author, &body, &at)
		messages = append(messages, map[string]any{"id": mid, "author_type": authorType, "author": author, "body": body, "created_at": at})
	}
	ticket["messages"] = messages
	httpx.WriteJSON(w, 200, ticket)
}

func (s *Handler) OpsSupport(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/ops/support" {
		rows, err := s.DB.Query(r.Context(), `SELECT t.id,t.subject,n.name,u.name,t.category,t.status,COALESCE(a.display_name,a.email),t.created_at,t.updated_at FROM support_tickets t JOIN nurseries n ON n.id=t.nursery_id JOIN users u ON u.id=t.created_by_user_id LEFT JOIN ops_admins a ON a.id=t.assigned_admin_id ORDER BY t.updated_at DESC LIMIT 200`)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id int64
			var subject, nursery, customer, category, status string
			var assigned *string
			var created, updated time.Time
			_ = rows.Scan(&id, &subject, &nursery, &customer, &category, &status, &assigned, &created, &updated)
			items = append(items, map[string]any{"id": id, "reference": fmt.Sprintf("GF-%d", id), "subject": subject, "nursery": nursery, "customer": customer, "category": category, "status": status, "assigned_admin": assigned, "created_at": created, "updated_at": updated})
		}
		httpx.WriteJSON(w, 200, items)
		return
	}
	id, action, err := httpx.ParseIDPath(r.URL.Path, "/api/ops/support/")
	if err != nil {
		httpx.NotFound(w)
		return
	}
	admin := opsauth.OpsCurrent(r)
	if action == "reply" {
		var in struct{ Body, Status string }
		if !httpx.Decode(w, r, &in) {
			return
		}
		if strings.TrimSpace(in.Body) == "" {
			httpx.Validation(w, map[string]string{"body": "Reply is required"})
			return
		}
		if in.Status == "" {
			in.Status = "waiting_for_customer"
		}
		tx, e := s.DB.Begin(r.Context())
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer tx.Rollback(r.Context())
		var messageID int64
		err = tx.QueryRow(r.Context(), `WITH changed AS (UPDATE support_tickets SET assigned_admin_id=COALESCE(assigned_admin_id,$2),status=$3,updated_at=now() WHERE id=$1 AND status<>'closed' RETURNING id) INSERT INTO support_messages(ticket_id,author_type,admin_id,body) SELECT id,'admin',$2,$4 FROM changed RETURNING id`, id, admin.ID, in.Status, in.Body).Scan(&messageID)
		if err != nil {
			httpx.NotFound(w)
			return
		}
		if err = s.Jobs.EnqueueSupportTx(r.Context(), tx, support.Notification{TicketID: id, MessageID: messageID, Event: "admin_reply", Audience: "customer"}); err != nil {
			httpx.Internal(w, err)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			httpx.Internal(w, err)
			return
		}
		opsaudit.Record(s.DB, r, admin.ID, "support_reply_enqueued", "support_ticket", fmt.Sprint(id), nil)
		w.WriteHeader(204)
		return
	}
	if action == "status" {
		var in struct{ Status string }
		if !httpx.Decode(w, r, &in) {
			return
		}
		valid := map[string]bool{"open": true, "in_progress": true, "waiting_for_customer": true, "resolved": true, "closed": true}
		if !valid[in.Status] {
			httpx.Validation(w, map[string]string{"status": "Choose a valid status"})
			return
		}
		tx, e := s.DB.Begin(r.Context())
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer tx.Rollback(r.Context())
		var previous string
		err = tx.QueryRow(r.Context(), `UPDATE support_tickets t SET status=$2,updated_at=now(),resolved_at=CASE WHEN $2='resolved' THEN now() ELSE resolved_at END,closed_at=CASE WHEN $2='closed' THEN now() ELSE closed_at END WHERE t.id=$1 RETURNING status`, id, in.Status).Scan(&previous)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if in.Status == "resolved" || in.Status == "closed" || in.Status == "in_progress" {
			if err = s.Jobs.EnqueueSupportTx(r.Context(), tx, support.Notification{TicketID: id, Event: "ticket_" + in.Status, Audience: "customer"}); err != nil {
				httpx.Internal(w, err)
				return
			}
		}
		if err = tx.Commit(r.Context()); err != nil {
			httpx.Internal(w, err)
			return
		}
		opsaudit.Record(s.DB, r, admin.ID, "support_ticket_status_changed", "support_ticket", fmt.Sprint(id), map[string]string{"status": in.Status})
		w.WriteHeader(204)
		return
	}
	if action == "" && r.Method == http.MethodGet {
		var subject, category, status, priority, nursery, customer, emailAddr, plan string
		var assigned *string
		var created, updated time.Time
		err = s.DB.QueryRow(r.Context(), `SELECT t.subject,t.category,t.status,t.priority,n.name,u.name,u.email,COALESCE(sub.complimentary_plan,sub.plan),COALESCE(a.display_name,a.email),t.created_at,t.updated_at FROM support_tickets t JOIN nurseries n ON n.id=t.nursery_id JOIN users u ON u.id=t.created_by_user_id JOIN subscriptions sub ON sub.nursery_id=n.id LEFT JOIN ops_admins a ON a.id=t.assigned_admin_id WHERE t.id=$1`, id).Scan(&subject, &category, &status, &priority, &nursery, &customer, &emailAddr, &plan, &assigned, &created, &updated)
		if err != nil {
			httpx.NotFound(w)
			return
		}
		rows, e := s.DB.Query(r.Context(), `SELECT m.id,m.author_type,COALESCE(u.name,a.display_name,a.email,'System'),m.body,m.created_at FROM support_messages m LEFT JOIN users u ON u.id=m.user_id LEFT JOIN ops_admins a ON a.id=m.admin_id WHERE m.ticket_id=$1 ORDER BY m.created_at`, id)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer rows.Close()
		messages := []map[string]any{}
		for rows.Next() {
			var mid int64
			var typ, author, body string
			var at time.Time
			_ = rows.Scan(&mid, &typ, &author, &body, &at)
			messages = append(messages, map[string]any{"id": mid, "author_type": typ, "author": author, "body": body, "created_at": at})
		}
		httpx.WriteJSON(w, 200, map[string]any{"id": id, "reference": fmt.Sprintf("GF-%d", id), "subject": subject, "category": category, "status": status, "priority": priority, "nursery": nursery, "customer": customer, "customer_email": emailAddr, "plan": plan, "assigned_admin": assigned, "created_at": created, "updated_at": updated, "messages": messages})
		return
	}
	httpx.NotFound(w)
}

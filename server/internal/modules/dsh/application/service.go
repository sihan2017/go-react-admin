package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"

	authzapp "github.com/zhoujian/go-react-admin/server/internal/modules/authz/application"
	"github.com/zhoujian/go-react-admin/server/internal/modules/dsh/domain"
	"github.com/zhoujian/go-react-admin/server/internal/platform/config"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
	"github.com/zhoujian/go-react-admin/server/internal/shared/uow"
)

const (
	TaskDeliverRevocation = "dsh.revocation.deliver"
	TaskRecoverRevocation = "dsh.revocation.recover"
)

// InteractiveSessionValidator rechecks persistent login and user state at the
// forward-auth boundary; a valid JWT signature alone is not admission.
type InteractiveSessionValidator interface {
	ValidateInteractiveSession(ctx context.Context, p principal.Principal) error
}

// Scheduler enqueues delivery wake-ups after the outbox transaction commits.
type Scheduler interface {
	Started() bool
	EnqueueUnique(ctx context.Context, taskName string, payload any) (int64, error)
}

// Service owns platform application admission and reliable DSH notifications.
type Service struct {
	repo          domain.RevocationRepository
	authz         *authzapp.AuthzService
	sessions      InteractiveSessionValidator
	scheduler     Scheduler
	revocationURL string
	credential    string
	httpClient    *http.Client
}

func NewService(
	repo domain.RevocationRepository,
	authz *authzapp.AuthzService,
	sessions InteractiveSessionValidator,
	scheduler Scheduler,
	cfg config.DSHConfig,
) *Service {
	timeout := cfg.DeliveryTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &Service{
		repo: repo, authz: authz, sessions: sessions, scheduler: scheduler,
		revocationURL: cfg.RevocationURL, credential: cfg.ServiceCredential,
		httpClient: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// AuthenticateInteractive rejects machine credentials and validates the same
// platform login session used by the management application.
func (s *Service) AuthenticateInteractive(ctx context.Context, p principal.Principal) error {
	if p.Kind != principal.KindUser || p.ID == "" || p.SessionID == "" || !slices.Contains(p.Audience, "dsh") {
		return apperr.Unauthorized("an interactive platform DSH session is required")
	}
	if s.sessions == nil {
		return apperr.Internal("interactive session validation is unavailable", nil)
	}
	return s.sessions.ValidateInteractiveSession(ctx, p)
}

// RequireApplication keeps management and DSH access independent. Menu
// visibility is deliberately not an application access grant.
func (s *Service) RequireApplication(ctx context.Context, p principal.Principal, application string) error {
	permission := ""
	switch application {
	case "admin":
		permission = "app:admin:access"
	case "dsh":
		permission = "app:dsh:access"
	case "session":
		if p.Kind != principal.KindUser || p.ID == "" || p.SessionID == "" || !slices.Contains(p.Audience, "dsh") {
			return apperr.Unauthorized("an interactive platform DSH session is required")
		}
		return nil
	default:
		return apperr.Forbidden("unknown application")
	}
	session, err := s.authz.Session(ctx, p)
	if err != nil {
		return err
	}
	if !session.HasPermission(permission) {
		return apperr.Forbidden("application access required")
	}
	return nil
}

func (s *Service) PublishSessionRevocation(ctx context.Context, tenantID, userID, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	return s.saveAndQueue(ctx, domain.RevocationEvent{
		EventID: "session.revoked:" + sessionID, Type: domain.EventSessionRevoked,
		TenantID: tenantID, UserID: userID, LoginSessionID: sessionID, OccurredAt: time.Now().UTC(),
	})
}

func (s *Service) PublishUserRevocation(ctx context.Context, tenantID, userID string) error {
	if userID == "" {
		return nil
	}
	now := time.Now().UTC()
	return s.saveAndQueue(ctx, domain.RevocationEvent{
		EventID: fmt.Sprintf("user.revoked:%s:%s:%d", tenantID, userID, now.UnixNano()),
		Type:    domain.EventUserRevoked, TenantID: tenantID, UserID: userID, OccurredAt: now,
	})
}

// PublishAuthorizationRevision records one event per affected user. A
// tenant-wide event is required when the affected set cannot be computed.
func (s *Service) PublishAuthorizationRevision(ctx context.Context, tenantID string, revision int64, userIDs []string, tenantWide bool) error {
	if tenantWide {
		return s.saveAndQueue(ctx, domain.RevocationEvent{
			EventID: fmt.Sprintf("authorization.changed:%s:%d:*", tenantID, revision),
			Type:    domain.EventAuthorizationChanged, TenantID: tenantID,
			PolicyRevision: revision, OccurredAt: time.Now().UTC(),
		})
	}
	seen := map[string]bool{}
	for _, userID := range userIDs {
		if userID == "" || seen[userID] {
			continue
		}
		seen[userID] = true
		if err := s.saveAndQueue(ctx, domain.RevocationEvent{
			EventID: fmt.Sprintf("authorization.changed:%s:%d:%s", tenantID, revision, userID),
			Type:    domain.EventAuthorizationChanged, TenantID: tenantID, UserID: userID,
			PolicyRevision: revision, OccurredAt: time.Now().UTC(),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) saveAndQueue(ctx context.Context, event domain.RevocationEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if err := s.repo.SaveEvent(ctx, event, payload); err != nil {
		return err
	}
	persisted, err := s.repo.PendingEvent(ctx, event.EventID)
	if err != nil {
		return err
	}
	if persisted == nil {
		return nil
	}
	event = *persisted
	uow.AfterCommit(ctx, func(callbackCtx context.Context) {
		if s.scheduler == nil || !s.scheduler.Started() {
			return
		}
		if _, err := s.scheduler.EnqueueUnique(callbackCtx, TaskDeliverRevocation, event); err != nil {
			// Do not log event payloads or implementation errors: both can carry
			// session identifiers. The periodic recovery task remains authoritative.
			slog.Warn("DSH revocation wake-up failed; event remains pending")
		}
	})
	return nil
}

// HandleDelivery executes one unique River wake-up from its durable event ID.
func (s *Service) HandleDelivery(ctx context.Context, payload json.RawMessage) error {
	var event domain.RevocationEvent
	if err := json.Unmarshal(payload, &event); err != nil || event.EventID == "" {
		return errors.New("invalid DSH revocation delivery payload")
	}
	return s.DeliverEvent(ctx, event.EventID)
}

// DeliverPending recovers events whose process stopped or whose earlier HTTP
// delivery failed. It is safe to run concurrently: DSH consumption is idempotent.
func (s *Service) DeliverPending(ctx context.Context) error {
	events, err := s.repo.PendingEvents(ctx, 100)
	if err != nil {
		return err
	}
	for _, event := range events {
		if err := s.DeliverEvent(ctx, event.EventID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) DeliverEvent(ctx context.Context, eventID string) error {
	event, err := s.repo.PendingEvent(ctx, eventID)
	if err != nil || event == nil {
		return err
	}
	if s.revocationURL == "" || s.credential == "" {
		return s.deliveryFailed(ctx, eventID, errors.New("delivery is not configured"), "delivery is not configured")
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.revocationURL, bytes.NewReader(payload))
	if err != nil {
		return s.deliveryFailed(ctx, eventID, err, "invalid delivery endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.credential)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return s.deliveryFailed(ctx, eventID, err, "delivery request failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("delivery returned HTTP %d", resp.StatusCode)
		return s.deliveryFailed(ctx, eventID, err, fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
	return s.repo.MarkDelivered(ctx, eventID, time.Now().UTC())
}

func (s *Service) deliveryFailed(ctx context.Context, eventID string, cause error, safeReason string) error {
	if err := s.repo.RecordDeliveryFailure(ctx, eventID, safeReason); err != nil {
		return err
	}
	return cause
}

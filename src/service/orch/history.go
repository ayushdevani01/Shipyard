package orch

import (
	"context"
	"errors"
	"time"

	"github.com/ayushdevani01/shipyard/src/repo"
	"github.com/ayushdevani01/shipyard/src/service/stream"
)

func (o *Orchestrator) EnsureProjectSession(ctx context.Context, owner, aud, projectID string) (*repo.Session, error) {
	if _, err := o.GetProject(ctx, owner, aud, projectID); err != nil {
		return nil, err
	}
	id := "project-" + projectID
	if s, err := o.cfg.Store.GetSession(ctx, owner, id); err == nil {
		if s.Status == repo.SessionStatusFailed {
			s.Status = repo.SessionStatusActive
			if err := o.cfg.Store.UpdateSession(ctx, owner, s); err != nil {
				return nil, err
			}
		}
		return s, nil
	} else if !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	s := &repo.Session{ID: id, ProjectID: projectID, OwnerSub: owner, Status: repo.SessionStatusActive, CreatedAt: time.Now().UTC()}
	if err := o.cfg.Store.CreateSession(ctx, owner, s); err != nil {
		if errors.Is(err, repo.ErrConflict) {
			return o.cfg.Store.GetSession(ctx, owner, id)
		}
		return nil, err
	}
	return s, nil
}

func (o *Orchestrator) ListProjectSessions(ctx context.Context, owner, aud, projectID string) ([]repo.Session, error) {
	if _, err := o.GetProject(ctx, owner, aud, projectID); err != nil {
		return nil, err
	}
	return o.cfg.Store.ListSessionsByProject(ctx, owner, projectID)
}

func (o *Orchestrator) SessionEvents(ctx context.Context, owner, id string, after int64) ([]repo.SessionEvent, error) {
	return o.cfg.Store.ListSessionEvents(ctx, owner, id, after, 500)
}

// SessionEventPage returns persisted messages and the current turn state.
// An old running event can survive a control-plane restart.
func (o *Orchestrator) SessionEventPage(ctx context.Context, owner, id string, after int64, limit int) ([]repo.SessionEvent, bool, error) {
	session, err := o.GetSession(ctx, owner, id)
	if err != nil {
		return nil, false, err
	}
	events, err := o.cfg.Store.ListSessionEvents(ctx, owner, id, after, limit)
	active, running := o.runs.Load(session.ProjectID)
	return events, running && active == id, err
}

func (o *Orchestrator) recordEvent(ctx context.Context, owner, id string, event stream.Event) (stream.Event, error) {
	if event.TS == 0 {
		event.TS = time.Now().UnixMilli()
	}
	e := repo.SessionEvent{SessionID: id, Type: event.Type, Payload: event.Payload, TS: event.TS}
	if err := o.cfg.Store.AppendSessionEvent(ctx, owner, &e); err != nil {
		return event, err
	}
	event.ID = e.ID
	event.Seq = e.Seq
	return event, nil
}

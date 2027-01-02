package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
)

// Only these signed facts survive acceptance. URLs, credentials,
// messages, and the original body never go into a work item.
type pushFacts struct {
	Login  string `json:"login,omitempty"` // Display only, never used for authorization.
	Before string `json:"before,omitempty"`
	Head   string `json:"head,omitempty"`
}

type receipt struct {
	id, integration, project, lease uuid.UUID
	source, ref, sha, provider      string
	facts                           pushFacts
	attempts                        int
}

func (s *Store) receive(ctx context.Context, id uuid.UUID, epoch *uuid.UUID, provider, event, delivery, signature string, body []byte) error {
	if err := s.ready(); err != nil {
		return err
	}
	if s.Engine == nil || !deliveryOK(event) || len(event) > 64 || !deliveryOK(delivery) || len(body) == 0 || len(body) > maxBody {
		return ErrInvalid
	}
	conn, secret, err := s.webhookSecret(ctx, id)
	if err != nil {
		return err
	}
	if conn.Status != "active" || provider != "" && provider != conn.Provider {
		return ErrConflict
	}
	if epoch != nil {
		secret = epochSecret(secret, *epoch)
	}
	if !validSignature(body, secret, signature) {
		return ErrUnauthenticated
	}
	fingerprint := sha256.Sum256(body)
	var payload struct {
		Sender struct {
			Login string `json:"login"`
		} `json:"sender"`
		After  string `json:"after"`
		Before string `json:"before"`
		Ref    string `json:"ref"`
		Head   *struct {
			ID string `json:"id"`
		} `json:"head_commit"`
		Repository struct {
			ID int64 `json:"id"`
		} `json:"repository"`
	}
	var facts pushFacts
	if event == "push" {
		if json.Unmarshal(body, &payload) != nil || payload.Repository.ID <= 0 {
			return ErrInvalid
		}
		if _, _, ok := splitGitRef(payload.Ref); !ok || len(payload.Ref) > 1024 || (!exactSHA(payload.After) && !zeroSHA(payload.After)) {
			return ErrInvalid
		}
		if deliveryOK(payload.Sender.Login) {
			facts.Login = payload.Sender.Login
		}
		if exactSHA(payload.Before) {
			facts.Before = strings.ToLower(payload.Before)
		}
		if payload.Head != nil && exactSHA(payload.Head.ID) {
			facts.Head = strings.ToLower(payload.Head.ID)
		}
	}
	rid := uuid.New()
	var duplicate, conflict, queued bool
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var current string
		if err := tx.QueryRow(ctx, `SELECT xmin::text FROM git_integrations WHERE id=$1 AND status='active' FOR SHARE`, id).Scan(&current); err != nil {
			return err
		}
		if conn.revision != current {
			return ErrConflict
		}
		var project *uuid.UUID
		source, detail := "ignored/"+fmt.Sprint(epoch), "ignored"
		var work any
		if event == "pull_request" {
			detail = "pull_request_disabled"
		}
		if event == "push" {
			var archived, removed bool
			err := tx.QueryRow(ctx, `SELECT project_id,`+engine.SourceSQL+`,archived,removed_at IS NOT NULL
 FROM repositories r WHERE integration_id=$1 AND external_id=$2 AND project_id IS NOT NULL
 AND source_epoch IS NOT DISTINCT FROM $3::uuid FOR SHARE`, id, strconv.FormatInt(payload.Repository.ID, 10), epoch).Scan(&project, &source, &archived, &removed)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				detail = "unlinked"
			case err != nil:
				return err
			case archived:
				detail = "archived"
			case removed:
				detail = "removed"
			case zeroSHA(payload.After):
				detail = "deleted"
			default:
				queued = true
				detail = "queued"
				work = facts
			}
		}
		// Never assign old receipts a guessed epoch, nor revive one by replay.
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM webhook_deliveries WHERE integration_id=$1 AND delivery_id=$2 AND source_key='')`, id, delivery).Scan(&duplicate); err != nil || duplicate {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries(id,integration_id,delivery_id,event,detail,created_at,source_key,provider,project_id,fingerprint,git_ref,commit_sha,facts,next_try,updated_at)
 VALUES ($1,$2,$3,$4,$5,now(),$6,$7,$8,$9,$10,$11,$12,CASE WHEN $13 THEN now() END,now())
 ON CONFLICT (integration_id,delivery_id,source_key) DO NOTHING`, rid, id, delivery, event, detail, source, conn.Provider, project, fingerprint[:], payload.Ref, strings.ToLower(payload.After), work, queued)
		if err != nil || tag.RowsAffected() == 1 {
			return err
		}
		duplicate = true
		var previous []byte
		var kind string
		if err = tx.QueryRow(ctx, `SELECT event,fingerprint FROM webhook_deliveries WHERE integration_id=$1 AND delivery_id=$2 AND source_key=$3`, id, delivery, source).Scan(&kind, &previous); err != nil {
			return err
		}
		if kind != event || !bytes.Equal(previous, fingerprint[:]) {
			conflict = true
			_, err = tx.Exec(ctx, `INSERT INTO audit_events(id,actor_id,action,target,result,request_id,created_at,project_id,organization_id)
 VALUES($1,NULL,'git.delivery.conflict',$2,'rejected',$3,now(),$4,$5)`, uuid.New(), id.String(), delivery, project, conn.OrganizationID)
		}
		return err
	})
	if err != nil {
		return err
	}
	if conflict {
		return ErrConflict
	}
	if duplicate {
		return ErrDuplicate
	}
	if queued && !s.AsyncDeliveries {
		// Embedded servers can process a receipt inline. Durability and the
		// recovery path are identical even if this request is canceled.
		_, err = s.processOne(ctx, &rid)
	}
	return err
}

// ProcessDelivery leases one due receipt. Other workers and restarted
// processes use the same path. Database time is authoritative for the lease.
func (s *Store) ProcessDelivery(ctx context.Context) (bool, error) { return s.processOne(ctx, nil) }

func (s *Store) processOne(ctx context.Context, id *uuid.UUID) (bool, error) {
	var job receipt
	var raw []byte
	job.lease = uuid.New()
	err := s.Pool.QueryRow(ctx, `WITH candidate AS (
 SELECT id FROM webhook_deliveries WHERE next_try<=now() AND ($1::uuid IS NULL OR id=$1)
 ORDER BY next_try,id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE webhook_deliveries w SET lease_id=$2,next_try=now()+interval '90 seconds',updated_at=now(),detail='processing',attempts=attempts+1
 FROM candidate WHERE w.id=candidate.id
 RETURNING w.id,integration_id,project_id,source_key,git_ref,commit_sha,provider,facts,attempts`, id, job.lease).
		Scan(&job.id, &job.integration, &job.project, &job.source, &job.ref, &job.sha, &job.provider, &raw, &job.attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	work, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	if job.attempts > 6 {
		return true, s.failReceipt(ctx, job, "retry_exhausted", false)
	}
	if json.Unmarshal(raw, &job.facts) != nil {
		return true, s.failReceipt(ctx, job, "invalid_event", false)
	}
	err = s.dispatchPush(engine.WithGitSource(work, job.source), job)
	switch {
	case err == nil, errors.Is(err, engine.ErrDeliverySeen):
		return true, nil
	case errors.Is(err, engine.ErrConflict), errors.Is(err, ErrConflict), errors.Is(err, pgx.ErrNoRows):
		return true, s.failReceipt(ctx, job, "source_changed", false)
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, identity.ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrUnauthenticated):
		return true, s.failReceipt(ctx, job, "access_denied", false)
	case errors.Is(err, ErrContent), errors.Is(err, ErrInvalid):
		return true, s.failReceipt(ctx, job, "invalid_content", false)
	case errors.Is(err, ErrIncomplete), errors.Is(err, ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		return true, s.failReceipt(ctx, job, "files_unavailable", true)
	default:
		return true, s.failReceipt(ctx, job, "dispatch_failed", true)
	}
}

func (s *Store) failReceipt(ctx context.Context, job receipt, code string, retry bool) error {
	retry = retry && job.attempts < 6
	_, err := s.Pool.Exec(ctx, `UPDATE webhook_deliveries SET diagnostic=$3,lease_id=NULL,updated_at=now(),
 detail=CASE WHEN $4 THEN 'retrying' ELSE $3 END,
 next_try=CASE WHEN $4 THEN now()+make_interval(secs=>$5) END,
 facts=CASE WHEN $4 THEN facts END WHERE id=$1 AND lease_id=$2 AND next_try>now()`, job.id, job.lease, code, retry, 1<<min(job.attempts, 6))
	return err
}

func (s *Store) dispatchPush(ctx context.Context, job receipt) error {
	conn, _, err := s.webhookSecret(ctx, job.integration)
	if err != nil {
		return err
	}
	if conn.Status != "active" || conn.Provider != job.provider {
		return ErrConflict
	}
	var owner, name string
	meta := engine.RunMeta{Initiator: job.facts.Login, GitSource: job.source, SHA: job.sha, Ref: job.ref, Trigger: "webhook", Verified: true, Provider: job.provider, BeforeSHA: job.facts.Before}
	err = s.Pool.QueryRow(ctx, `SELECT clone_url,owner,name,default_branch FROM repositories r WHERE project_id=$1 AND `+engine.SourceSQL+`=$2 AND NOT archived AND removed_at IS NULL`, job.project, job.source).Scan(&meta.Repository, &owner, &name, &meta.DefaultBranch)
	if err != nil {
		return err
	}
	meta.RepositoryName = owner + "/" + name
	if strings.HasPrefix(job.ref, "refs/tags/") {
		resolved, err := s.commitForTag(ctx, conn, owner, name, job.ref)
		if err != nil {
			return ErrUnavailable
		}
		// Never silently replace the signed revision with a newer tag tip.
		pin := pinTagCommit(job.sha, job.facts.Head, resolved, job.facts.Head != "")
		if pin.Unresolved || pin.Raced || !exactSHA(resolved) {
			return s.failReceipt(ctx, job, "tag_unresolved", false)
		}
		if resolved != job.sha && job.facts.Head == "" {
			// A moving ref cannot prove the target of an annotated tag. Verify
			// the signed tag object itself, even when the live name resolves.
			remote, owner, name, _, token, e := s.projectRemote(ctx, job.project)
			if e != nil {
				return e
			}
			var tag struct {
				SHA    string `json:"sha"`
				Object struct {
					Type string `json:"type"`
					SHA  string `json:"sha"`
				} `json:"object"`
			}
			if e = readGitObject(ctx, remote, token, owner, name, "git/tags/"+job.sha, &tag, 1<<20); e != nil {
				return e
			}
			if tag.SHA != job.sha || tag.Object.Type != "commit" || tag.Object.SHA != resolved {
				return s.failReceipt(ctx, job, "tag_unresolved", false)
			}
		}
		meta.SHA = pin.SHA
		meta.TagMoved = meta.BeforeSHA != ""
	} else {
		meta.Diff = encodeDiff(s.compareDiff(ctx, conn, owner, name, meta.BeforeSHA, job.sha))
	}
	plan := engine.DeliveryPlan{Receipt: job.id, Lease: job.lease, Actor: conn.CreatedBy, Project: job.project, Meta: meta}
	if !s.ManagedOnly {
		if s.Documents == nil {
			return ErrUnavailable
		}
		files, err := s.ListPipelineFiles(ctx, job.project, meta.SHA)
		if err != nil {
			return err
		}
		for _, file := range files {
			doc, err := s.Documents.CompileExecution(ctx, conn.CreatedBy, job.project, file.Path, file.Source)
			var invalid *compiler.Invalid
			if err != nil && !errors.As(err, &invalid) {
				return err
			}
			plan.Documents = append(plan.Documents, engine.DeliveryDocument{Path: file.Path, Document: doc})
		}
	}
	return s.Engine.CommitDelivery(ctx, plan)
}

func (s *Store) RunDeliveries(ctx context.Context, log *slog.Logger) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			worked, err := s.ProcessDelivery(ctx)
			if err != nil && ctx.Err() == nil {
				log.Warn("git delivery deferred", "reason", "database_unavailable")
			}
			if worked && err == nil {
				timer.Reset(0)
			} else {
				timer.Reset(time.Second)
			}
		}
	}
}

package engine

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/identity"
)

type deliveryTransaction struct {
	tx      pgx.Tx
	project identity.Project
}

// A nil document denotes a file the compiler rejected. An empty set means
// the complete tree contained no supported paths.
type DeliveryDocument struct {
	Path     string
	Document *compiler.ExecutionDocument
}

type DeliveryPlan struct {
	Receipt, Lease, Actor, Project uuid.UUID
	Meta                           RunMeta
	Documents                      []DeliveryDocument
}

// CommitDelivery does no provider I/O. The lease, source, all decisions, runs
// and receipt are committed together, or all are discarded for recovery.
func (s *Store) CommitDelivery(ctx context.Context, p DeliveryPlan) error {
	project, err := s.Accounts.GetProject(ctx, p.Actor, p.Project)
	if err != nil {
		return err
	}
	if !project.Allows(identity.PermPipelineRun) {
		return identity.ErrForbidden
	}
	var diff compiler.Diff
	if len(p.Meta.Diff) > 0 {
		if err := json.Unmarshal(p.Meta.Diff, &diff); err != nil {
			return err
		}
	}
	var started []uuid.UUID
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM projects WHERE id=$1 FOR NO KEY UPDATE", p.Project); err != nil {
			return err
		}
		if err := matchSource(ctx, tx, p.Project, p.Meta.GitSource, p.Meta.Repository); err != nil {
			return err
		}
		var receipt uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM webhook_deliveries WHERE id=$1 AND project_id=$2 AND source_key=$3 AND lease_id=$4 AND next_try>clock_timestamp() FOR UPDATE`,
			p.Receipt, p.Project, p.Meta.GitSource, p.Lease).Scan(&receipt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDeliverySeen
		}
		if err != nil {
			return err
		}

		detail := "no_document"
		var primary *uuid.UUID
		batch := &deliveryTransaction{tx, project}
		record := func(path, outcome, digest string, meta RunMeta) error {
			var id *uuid.UUID
			if outcome == "" {
				run, _, err := s.createRun(ctx, p.Actor, p.Project, uuid.Nil, "webhook:"+receipt.String()+":"+path, "webhook", meta, batch)
				if err != nil {
					return err
				}
				id = &run.ID
				started = append(started, run.ID)
				if primary == nil {
					primary = id
				}
				outcome = "started"
			}
			if deliveryPriority(outcome) > deliveryPriority(detail) {
				detail = outcome
			}
			_, err := tx.Exec(ctx, `INSERT INTO git_delivery_documents(receipt_id,path,outcome,digest,pipeline_id) VALUES($1,$2,$3,$4,$5)`, receipt, path, outcome, digest, id)
			return err
		}
		if len(p.Documents) == 0 {
			// A saved managed root is eligible only in a project without any Git
			// definition. Never launch the last configuration of an unrelated path.
			meta := p.Meta
			var raw []byte
			var enabled bool
			err := tx.QueryRow(ctx, `SELECT d.id,s.id,s.compiled,d.enabled FROM pipeline_definitions d JOIN pipeline_snapshots s ON s.id=d.snapshot_id AND s.project_id=d.project_id
 WHERE d.project_id=$1 AND d.source_kind='managed' AND d.path='.flow.yaml' AND NOT d.missing
 AND NOT EXISTS(SELECT FROM pipeline_definitions WHERE project_id=$1 AND source_kind='git') FOR SHARE OF d`, p.Project).Scan(&meta.DefinitionID, &meta.SnapshotID, &raw, &enabled)
			if err == nil {
				var snapshot compiler.Snapshot
				if err := json.Unmarshal(raw, &snapshot); err != nil {
					return err
				}
				reason := compiler.AdmitDelivery(snapshot, meta.Ref, diff).Reason
				if !enabled {
					reason = "disabled"
				}
				if err := record(".flow.yaml", reason, snapshot.Digest, meta); err != nil {
					return err
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		for _, file := range p.Documents {
			meta := p.Meta
			meta.Document = file.Document
			reason, digest := "invalid_document", ""
			if file.Document != nil {
				var disabled bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pipeline_definitions WHERE project_id=$1 AND source_kind='git' AND path=$2 AND NOT enabled)`, p.Project, file.Path).Scan(&disabled); err != nil {
					return err
				}
				digest = file.Document.Snapshot.Digest
				reason = compiler.AdmitDelivery(file.Document.Snapshot, meta.Ref, diff).Reason
				if disabled {
					reason = "disabled"
				}
			}
			if err := record(file.Path, reason, digest, meta); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE webhook_deliveries SET detail=$2,pipeline_id=$3,commit_sha=$4,next_try=NULL,lease_id=NULL,facts=NULL,updated_at=now(),diagnostic='' WHERE id=$1`, receipt, detail, primary, p.Meta.SHA)
		return err
	})
	if err == nil {
		for _, id := range started {
			s.notify(ctx, id)
		}
	}
	return err
}

func deliveryPriority(outcome string) int {
	switch outcome {
	case "started":
		return 6
	case "invalid_document":
		return 5
	case "path_filter_unavailable":
		return 4
	case "path_filtered":
		return 3
	case "disabled":
		return 2
	case "no_document":
		return 0
	default:
		return 1
	}
}

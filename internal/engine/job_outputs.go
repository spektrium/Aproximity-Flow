package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/variables"
)

var errInvalidOutput = errors.New("invalid job output")

func (s *Store) recordOutputs(ctx context.Context, tx pgx.Tx, attempt attemptRow, outputs map[string]string) error {
	var compiled []byte
	var name string
	if err := tx.QueryRow(ctx, `
		SELECT s.compiled, j.name FROM job_runs j
		JOIN pipeline_runs pr ON pr.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = pr.snapshot_id WHERE j.id = $1`, attempt.JobID).Scan(&compiled, &name); err != nil {
		return err
	}
	var snapshot compiler.Snapshot
	if err := json.Unmarshal(compiled, &snapshot); err != nil {
		return errInvalidOutput
	}
	var declared []compiler.JobOutput
	for _, job := range snapshot.Jobs {
		if job.Name == name {
			declared = job.Outputs
			break
		}
	}
	if len(outputs) != len(declared) || len(outputs) > 16 {
		return errInvalidOutput
	}
	var masks []string
	if len(outputs) > 0 && s.OutputMasks != nil {
		var err error
		masks, err = s.OutputMasks(ctx, tx, attempt.ID)
		if err != nil {
			return err
		}
	}
	size := 0
	for _, decl := range declared {
		value, ok := outputs[decl.Name]
		size += len(value)
		if !ok || decl.Sensitive || !compiler.ValidJobOutput(decl.Type, value) || size > 8<<10 {
			return errInvalidOutput
		}
		matched, err := variables.ContainsSecret(strings.NewReader(value), masks)
		if err != nil {
			return err
		}
		if matched {
			return errInvalidOutput
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO job_outputs (job_id, attempt_id, name, value) VALUES ($1, $2, $3, $4)
			ON CONFLICT (job_id, name) DO UPDATE SET attempt_id = EXCLUDED.attempt_id, value = EXCLUDED.value, sensitive = false`,
			attempt.JobID, attempt.ID, decl.Name, value); err != nil {
			return err
		}
	}
	return nil
}

func dependencyOutputs(ctx context.Context, tx pgx.Tx, pipelineID uuid.UUID, needs []string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	rows, err := tx.Query(ctx, `
		SELECT j.name, o.name, o.value FROM job_runs j
		JOIN LATERAL (
			SELECT id, status FROM job_attempts WHERE job_id = j.id ORDER BY number DESC LIMIT 1
		) last ON last.status = 'succeeded'
		JOIN job_outputs o ON o.job_id = j.id AND o.attempt_id = last.id AND NOT o.sensitive
		WHERE j.pipeline_id = $1 AND j.name = ANY($2::text[]) AND j.status = 'succeeded'`, pipelineID, needs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var job, name, value string
		if err := rows.Scan(&job, &name, &value); err != nil {
			return nil, err
		}
		if out[job] == nil {
			out[job] = map[string]string{}
		}
		out[job][name] = value
	}
	return out, rows.Err()
}

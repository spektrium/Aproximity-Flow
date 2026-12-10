package engine

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
)

var ErrPrivateInput = errors.New("required private job data is unavailable or conflicts with another input")

func privateDependencies(ctx context.Context, tx pgx.Tx, pipeline uuid.UUID, protected bool, inputs []compiler.PrivateConsumption, artifacts []GrantFile) ([]GrantFile, error) {
	files := make([]GrantFile, 0, len(inputs))
	for _, input := range inputs {
		var file GrantFile
		err := tx.QueryRow(ctx, `
			SELECT o.id,o.sha256 FROM private_job_objects o
			JOIN job_runs j ON j.id=o.producer_job_id
			JOIN job_attempts a ON a.id=o.producer_attempt_id
			WHERE o.pipeline_id=$1 AND j.pipeline_id=$1 AND j.name=$2 AND o.name=$3
			  AND o.published_at IS NOT NULL AND o.cleanup_claim_until IS NULL
			  AND j.status='succeeded' AND a.status='succeeded' AND a.result='succeeded'
			  AND a.number=(SELECT max(x.number) FROM job_attempts x WHERE x.job_id=j.id AND x.status='succeeded' AND x.result='succeeded')
			  AND (NOT $4 OR o.protected)
			FOR SHARE OF o`, pipeline, input.From, input.Name, protected).Scan(&file.ID, &file.SHA256)
		if errors.Is(err, pgx.ErrNoRows) {
			if input.Required {
				return nil, ErrPrivateInput
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, other := range artifacts {
			if other.Path == input.Path {
				return nil, ErrPrivateInput
			}
		}
		file.Path, file.Private = input.Path, true
		files = append(files, file)
	}
	return files, nil
}

func pinPrivateBindings(ctx context.Context, tx pgx.Tx, attempt uuid.UUID, files []GrantFile) error {
	for _, file := range files {
		if _, err := tx.Exec(ctx, `INSERT INTO private_job_bindings (consumer_attempt_id,object_id,path) VALUES ($1,$2,$3)`,
			attempt, file.ID, file.Path); err != nil {
			return err
		}
	}
	return nil
}

func readPrivateBindings(ctx context.Context, tx pgx.Tx, attempt uuid.UUID) ([]GrantFile, error) {
	rows, err := tx.Query(ctx, `SELECT o.id,b.path,o.sha256 FROM private_job_bindings b
		JOIN private_job_objects o ON o.id=b.object_id WHERE b.consumer_attempt_id=$1 ORDER BY b.path`, attempt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GrantFile
	for rows.Next() {
		file := GrantFile{Private: true}
		if err := rows.Scan(&file.ID, &file.Path, &file.SHA256); err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	return out, rows.Err()
}

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/sysenv"
)

func copiedSystem(raw json.RawMessage) bool {
	text := strings.TrimSpace(string(raw))
	return text != "" && text != "{}" && text != "null"
}

func (s *Store) systemRecord(ctx context.Context, tx pgx.Tx, projectID, actor uuid.UUID, pipelineName, planDigest string, meta RunMeta) (sysenv.Record, []byte, error) {
	if copiedSystem(meta.System) {
		var rec sysenv.Record
		if err := json.Unmarshal(meta.System, &rec); err != nil {
			return sysenv.Record{}, nil, err
		}
		if meta.Trigger != "webhook" && actor != uuid.Nil {
			rec.ActorID = actor.String()
		}
		raw, err := json.Marshal(rec)
		return rec, raw, err
	}
	var projectName, owner, repo, clone, provider string
	err := tx.QueryRow(ctx, `
		SELECT p.name, coalesce(r.owner, ''), coalesce(r.name, ''), coalesce(r.clone_url, ''), coalesce(i.provider, '')
		FROM projects p
		LEFT JOIN repositories r ON r.project_id = p.id AND r.removed_at IS NULL
		LEFT JOIN git_integrations i ON i.id = r.integration_id
		WHERE p.id = $1`, projectID).Scan(&projectName, &owner, &repo, &clone, &provider)
	if err != nil {
		return sysenv.Record{}, nil, err
	}
	name := sysenv.RepositoryName(owner, repo)
	if left, right, ok := strings.Cut(meta.RepositoryName, "/"); ok {
		if cleaned := sysenv.RepositoryName(left, right); cleaned != "" {
			name = cleaned
		}
	}
	if meta.Provider != "" {
		provider = meta.Provider
	}
	repositoryURL := meta.Repository
	if repositoryURL == "" {
		repositoryURL = clone
	}
	actorID := ""
	if meta.Trigger != "webhook" && actor != uuid.Nil {
		actorID = actor.String()
	}
	rec := sysenv.Record{
		GitSource: meta.GitSource,
		BeforeSHA: meta.BeforeSHA, DefaultBranch: sysenv.CleanBranch(meta.DefaultBranch), Provider: provider,
		Repository: name, RepositoryURL: sysenv.SanitizeURL(repositoryURL), ProjectName: projectName,
		PipelineName: pipelineName, ActorID: actorID, TagMoved: meta.TagMoved,
	}
	if doc := meta.Document; doc != nil {
		sum := sha256.Sum256([]byte(doc.Source))
		rec.DocumentPath = doc.Path
		rec.SourceDigest = hex.EncodeToString(sum[:])
		rec.PlanDigest = planDigest
		rec.CompilerVersion = doc.Snapshot.CompilerVersion
	}
	raw, err := json.Marshal(rec)
	return rec, raw, err
}

func pinnedContext(rec sysenv.Record, meta RunMeta, projectID uuid.UUID, pipelineName string, runID uuid.UUID, number int, when time.Time, protected bool, server string) sysenv.Context {
	pipelineID := ""
	if meta.DefinitionID != uuid.Nil {
		pipelineID = meta.DefinitionID.String()
	}
	return sysenv.Context{
		Ref: meta.Ref, SHA: meta.SHA, BeforeSHA: rec.BeforeSHA, DefaultBranch: rec.DefaultBranch,
		Repository: rec.Repository, RepositoryURL: rec.RepositoryURL, Provider: rec.Provider,
		Trigger: meta.Trigger, Protected: protected, ProjectID: projectID.String(), ProjectName: rec.ProjectName,
		PipelineID: pipelineID, PipelineName: pipelineName, RunID: runID.String(), RunNumber: number,
		RunURL: sysenv.RunURL(server, runID), ServerURL: server, CreatedAt: when.UTC(),
		ActorID: rec.ActorID, ActorName: meta.Initiator,
	}
}

func (s *Store) assignmentContext(ctx context.Context, grant *Grant) (sysenv.Context, error) {
	var number, attempt int
	var created time.Time
	var sha, ref, trigger, actor, projectName, pipelineName, jobName, jobStage, runnerName, definition string
	var protected bool
	var raw []byte
	var projectID, runID, jobID, runnerID uuid.UUID
	err := s.Pool.QueryRow(ctx, `
		SELECT r.id, r.number, r.created_at, r.sha, r.git_ref, r.trigger_source, r.protected,
		       CASE WHEN r.trigger_source = 'webhook' THEN r.trigger_actor ELSE u.display_name END,
		       coalesce(r.system_context, '{}'::jsonb), coalesce(r.definition_id::text, ''),
		       p.id, p.name, coalesce(s.compiled->>'name', ''),
		       j.id, j.name, j.stage, a.number, ru.id, ru.name
		FROM job_attempts a
		JOIN job_runs j ON j.id = a.job_id
		JOIN pipeline_runs r ON r.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = r.snapshot_id
		JOIN projects p ON p.id = r.project_id
		JOIN users u ON u.id = r.created_by
		JOIN runners ru ON ru.id = $2
		WHERE a.id = $1`, grant.AttemptID, grant.RunnerID).Scan(
		&runID, &number, &created, &sha, &ref, &trigger, &protected, &actor, &raw, &definition,
		&projectID, &projectName, &pipelineName, &jobID, &jobName, &jobStage, &attempt, &runnerID, &runnerName)
	if err != nil {
		return sysenv.Context{}, err
	}
	var rec sysenv.Record
	_ = json.Unmarshal(raw, &rec)
	if rec.ProjectName == "" {
		rec.ProjectName = projectName
	}
	if rec.PipelineName == "" {
		rec.PipelineName = pipelineName
	}
	definitionID, _ := uuid.Parse(definition)
	return sysenv.Context{
		Ref: ref, SHA: sha, BeforeSHA: rec.BeforeSHA, DefaultBranch: rec.DefaultBranch,
		Repository: rec.Repository, RepositoryURL: rec.RepositoryURL, Provider: rec.Provider,
		Trigger: trigger, Protected: protected, ProjectID: projectID.String(), ProjectName: rec.ProjectName,
		PipelineID: definitionID.String(), PipelineName: rec.PipelineName, RunID: runID.String(), RunNumber: number,
		RunURL: sysenv.RunURL(s.PublicURL, runID), ServerURL: s.PublicURL, CreatedAt: created.UTC(),
		JobID: jobID.String(), JobName: jobName, JobStage: jobStage, Attempt: attempt,
		RunnerID: runnerID.String(), RunnerName: runnerName, Environment: grant.Environment,
		ActorID: rec.ActorID, ActorName: actor,
	}, nil
}

func runSystem(run Run, definition string, raw []byte, server string) *sysenv.View {
	var rec sysenv.Record
	_ = json.Unmarshal(raw, &rec)
	view := sysenv.Context{
		Ref: run.Ref, SHA: run.SHA, BeforeSHA: rec.BeforeSHA, DefaultBranch: rec.DefaultBranch,
		Repository: rec.Repository, RepositoryURL: rec.RepositoryURL, Provider: rec.Provider,
		Trigger: run.Trigger, Protected: run.Protected, ProjectID: run.ProjectID.String(), ProjectName: rec.ProjectName,
		PipelineID: definition, PipelineName: firstText(rec.PipelineName, run.Name), RunID: run.ID.String(), RunNumber: run.Number,
		RunURL: sysenv.RunURL(server, run.ID), ServerURL: server, CreatedAt: run.CreatedAt.UTC(),
		ActorID: rec.ActorID, ActorName: run.Initiator,
	}.View()
	return &view
}

func firstText(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (s *Store) admitRuntime(snapshot *compiler.Snapshot, rec sysenv.Record, meta RunMeta, projectID, runID uuid.UUID, number int, when time.Time, protected bool) error {
	pinned := pinnedContext(rec, meta, projectID, snapshot.Name, runID, number, when, protected, s.PublicURL)
	return compiler.ApplyConditions(snapshot.Jobs, compiler.ConditionEnv(snapshot.Inputs, pinned.Runtime()))
}

func (s *Store) finishSystem(ctx context.Context, grant *Grant) (map[string]string, error) {
	if s.Pool == nil || grant == nil || grant.AttemptID == uuid.Nil || grant.RunnerID == uuid.Nil {
		return nil, nil
	}
	pinned, err := s.assignmentContext(ctx, grant)
	if err != nil {
		return nil, err
	}
	jobEnv, steps, artifacts, services, err := compiler.FinishTemplates(grant.JobEnv, grant.Steps, grant.Artifacts, grant.Services, pinned.Runtime())
	if err != nil {
		return nil, err
	}
	grant.JobEnv, grant.Steps, grant.Artifacts, grant.Services = jobEnv, steps, artifacts, services
	grant.SystemContext = 1
	return pinned.Shell(), nil
}

func (s *Store) materializeArtifacts(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, jobName, environment string, paths []string) ([]string, error) {
	pinned, err := s.pinForJob(ctx, tx, jobID)
	if err != nil {
		return nil, err
	}
	pinned.JobName = jobName
	pinned.Environment = environment
	pinned.JobID = ""
	pinned.Attempt = 0
	pinned.RunnerID = ""
	pinned.RunnerName = ""
	_, _, resolved, _, err := compiler.FinishTemplates(nil, nil, paths, nil, pinned.Runtime())
	return resolved, err
}

func (s *Store) pinForJob(ctx context.Context, tx pgx.Tx, jobID uuid.UUID) (sysenv.Context, error) {
	var number int
	var created time.Time
	var sha, ref, trigger, actor, projectName, pipelineName, stage, definition string
	var protected bool
	var raw []byte
	var projectID, runID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT r.id, r.number, r.created_at, r.sha, r.git_ref, r.trigger_source, r.protected,
		       CASE WHEN r.trigger_source = 'webhook' THEN r.trigger_actor ELSE u.display_name END,
		       coalesce(r.system_context, '{}'::jsonb), coalesce(r.definition_id::text, ''),
		       p.id, p.name, coalesce(s.compiled->>'name', ''), j.stage
		FROM job_runs j
		JOIN pipeline_runs r ON r.id = j.pipeline_id
		JOIN pipeline_snapshots s ON s.id = r.snapshot_id
		JOIN projects p ON p.id = r.project_id
		JOIN users u ON u.id = r.created_by
		WHERE j.id = $1`, jobID).Scan(
		&runID, &number, &created, &sha, &ref, &trigger, &protected, &actor, &raw, &definition,
		&projectID, &projectName, &pipelineName, &stage)
	if err != nil {
		return sysenv.Context{}, err
	}
	var rec sysenv.Record
	_ = json.Unmarshal(raw, &rec)
	if rec.ProjectName == "" {
		rec.ProjectName = projectName
	}
	if rec.PipelineName == "" {
		rec.PipelineName = pipelineName
	}
	definitionID, _ := uuid.Parse(definition)
	return sysenv.Context{
		Ref: ref, SHA: sha, BeforeSHA: rec.BeforeSHA, DefaultBranch: rec.DefaultBranch,
		Repository: rec.Repository, RepositoryURL: rec.RepositoryURL, Provider: rec.Provider,
		Trigger: trigger, Protected: protected, ProjectID: projectID.String(), ProjectName: rec.ProjectName,
		PipelineID: definitionID.String(), PipelineName: rec.PipelineName, RunID: runID.String(), RunNumber: number,
		RunURL: sysenv.RunURL(s.PublicURL, runID), ServerURL: s.PublicURL, CreatedAt: created.UTC(),
		JobStage: stage, ActorID: rec.ActorID, ActorName: actor,
	}, nil
}

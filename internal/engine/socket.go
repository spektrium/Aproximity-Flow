package engine

import "strings"

const (
	dockerSocketTag  = "docker-socket"
	trustedDockerTag = "trusted-docker"
)

// socketAllowed reports whether this runner may mount the Docker socket into the job.
// The YAML tag is only a request. The runner must be protected, carry the admin tag
// trusted-docker, and the run must be a protected non-pull-request ref.
func socketAllowed(jobProtected, runnerProtected bool, runnerTags []string, trigger, ref string) bool {
	if !jobProtected || !runnerProtected || !containsTag(runnerTags, trustedDockerTag) {
		return false
	}
	if trigger == "pull_request" || strings.HasPrefix(ref, "refs/pull/") {
		return false
	}
	return true
}

// runnerModuleMatch keeps a version 3 plan away from a runner that has not
// advertised module ABI 1. Older plans do not carry compiler version 3.
func runnerModuleMatch(abi string) string {
	return `
AND (
	NOT EXISTS (
		SELECT 1 FROM pipeline_snapshots snap
		WHERE snap.id = pr.snapshot_id AND snap.compiler_version = '3'
	)
	OR ` + abi + ` >= 1
)`
}

// runnerServiceMatch keeps service containers and internal networks on a runner
// that advertised service ABI 1. A job without those requirements still matches.
func runnerServiceMatch(job, abi string) string {
	return `
AND (
	NOT EXISTS (
		SELECT 1 FROM job_gates g
		WHERE g.job_id = ` + job + `.id
		AND (
			(jsonb_typeof(g.services) = 'array' AND g.services <> '[]'::jsonb)
			OR g.network_enforced = 'internal'
		)
	)
	OR ` + abi + ` >= 1
)`
}

func containsTag(tags []string, want string) bool {
	for _, tag := range tags {
		if tag == want {
			return true
		}
	}
	return false
}

// runnerJobMatch is the claim predicate. docker-socket is not a runner capability:
// a runner tag of that name does not grant the socket. trusted-docker does, and only
// together with a protected runner, a protected job, and a ref that is not a pull request.
func runnerJobMatch(job, run, tags, protected string) string {
	return `
AND NOT EXISTS (
	SELECT 1 FROM jsonb_array_elements_text(` + job + `.tags) AS tag(value)
	WHERE tag.value <> '` + dockerSocketTag + `' AND tag.value <> ALL (` + tags + `)
)
AND (
	NOT (` + job + `.tags ? '` + dockerSocketTag + `')
	OR (
		` + protected + ` = true
		AND ` + job + `.protected
		AND '` + trustedDockerTag + `' = ANY (` + tags + `)
		AND ` + run + `.trigger_source IS DISTINCT FROM 'pull_request'
		AND ` + run + `.git_ref NOT LIKE 'refs/pull/%'
	)
)`
}

// jobContract reads the immutable per-job compiler contract, including matrix expansion.
func jobContract(job string) string {
	return `(SELECT spec FROM pipeline_snapshots snap,
		jsonb_array_elements(snap.compiled->'jobs') spec
		WHERE snap.id = pr.snapshot_id AND spec->>'name' = ` + job + `.name)`
}

func runnerCredentialMatch(job, abi, typed, checked string) string {
	spec := jobContract(job)
	return ` AND (
		CASE WHEN ` + spec + ` ? 'secret_scope' THEN ` + abi + ` >= 2 AND ` + typed + `
		WHEN COALESCE(jsonb_array_length(` + spec + `->'outputs'), 0) > 0 OR ` + spec + `->>'uses_job_outputs' = 'true' OR ` + spec + ` ? 'runner_protection' THEN ` + abi + ` >= 2
		WHEN ` + checked + ` AND NOT ` + typed + ` THEN NOT EXISTS (
			SELECT 1 FROM variables v
			LEFT JOIN job_gates gate ON gate.job_id = ` + job + `.id
			WHERE v.project_id = pr.project_id AND v.is_secret
				AND (pr.protected OR pr.trust_reason = 'ref_not_protected')
				AND (NOT v.protected_refs_only OR pr.protected)
				AND (NOT v.protected_runners_only OR ` + job + `.protected)
				AND (cardinality(v.allowed_environments) = 0 OR gate.environment_id = ANY(v.allowed_environments))
				AND (cardinality(v.allowed_sources) = 0 OR pr.trigger_source = ANY(v.allowed_sources))
				AND (v.delivery = 'file' OR v.requires_typed OR NOT v.protected_refs_only
					OR NOT v.protected_runners_only OR cardinality(v.allowed_environments) > 0 OR cardinality(v.allowed_sources) > 0)
		)
		ELSE true END
	)`
}

// Cross-class assignment requires explicit pipeline selection and an operator-set
// runner tag. Deployments and Docker socket jobs keep the same-class rule.
func runnerProtectionMatch(job, tags, protected string) string {
	mode := "COALESCE(" + jobContract(job) + "->>'runner_protection', '')"
	return ` AND (
		(` + mode + ` = '' AND ` + job + `.protected = ` + protected + `)
		OR (` + mode + ` = 'protected' AND ` + protected + ` AND ` + job + `.protected)
		OR (` + mode + ` = 'ordinary' AND NOT ` + protected + ` AND NOT ` + job + `.protected)
		OR (
			NOT (` + job + `.tags ? 'docker-socket')
			AND COALESCE(` + jobContract(job) + `->>'environment', '') = ''
			AND NOT EXISTS (SELECT 1 FROM job_gates gate
				WHERE gate.job_id = ` + job + `.id AND gate.environment_name <> '')
			AND (
				(` + mode + ` = 'protected' AND ` + protected + `
					AND pr.trust_reason = 'ref_not_protected' AND 'verified-refs' = ANY (` + tags + `))
				OR (` + mode + ` = 'ordinary' AND NOT ` + protected + `
					AND ` + job + `.protected AND 'protected-refs' = ANY (` + tags + `))
			)
		)
	)`
}

func runnerStateMatch(job, protected string) string {
	return ` AND (NOT COALESCE(` + jobContract(job) + ` ? 'managed_state', false)
		OR (` + protected + ` AND ` + job + `.protected AND pr.protected
			AND pr.trigger_source <> 'pull_request' AND pr.git_ref LIKE 'refs/%' AND pr.git_ref NOT LIKE 'refs/pull/%'))`
}

func runnerPrivateDataMatch(job, abi, enabled string) string {
	spec := jobContract(job)
	return ` AND (NOT COALESCE(` + spec + ` ?| ARRAY['data_publish','data_consume','storage_publish','storage_consume'],false)
		OR (` + enabled + ` AND ` + abi + `>=3))`
}

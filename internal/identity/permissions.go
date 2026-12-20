package identity

import "slices"

// Permission names follow the existing role model. A platform administrator
// does not bypass an organization. Project write may run a pipeline. Project
// admin may protect a run. Deploying to an environment is a separate grant.
const (
	PermProjectRead          = "project.read"
	PermPipelineRead         = "pipeline.read"
	PermPipelineWrite        = "pipeline.write"
	PermArtifactRead         = "artifact.read"
	PermLogsRead             = "job.logs.read"
	PermCancel               = "pipeline.cancel"
	PermPlay                 = "job.manual.run"
	PermPipelineRun          = "pipeline.run"
	PermPipelineRunProtected = "pipeline.run_protected"
	PermPipelineRetry        = "pipeline.retry"
	PermScheduleManage       = "schedule.manage"
	PermVariableManage       = "variable.manage"
	PermSecretMetadata       = "secret.metadata"
	PermEnvironmentDeploy    = "environment.deploy"
	PermEnvironmentApprove   = "environment.approve"
	PermEnvironmentManage    = "environment.manage"
	PermSecretManage         = "secret.manage"
	PermRunnerManage         = "runner.manage"
	PermProjectStorageRead   = "storage.project.read"
	PermProjectStorageWrite  = "storage.project.write"
	PermProjectStorageManage = "storage.project.manage"
	PermPrivateDataInspect   = "storage.private_data.inspect"
	PermStateRead            = "state.read"
	PermStateWrite           = "state.write"
	PermStateManage          = "state.manage"
	PermStateForceUnlock     = "state.force_unlock"
	PermAuditRead            = "audit.read"
	PermGroupManage          = "group.manage"
	PermMembersManage        = "project.members.manage"
)

// RoleAllows reports whether one organization or project role includes a permission.
// owner and admin are organization roles, and also the folded project role of an
// organization owner or admin. write, read, and admin are project roles.
// Instance administrators are not a role here.
func RoleAllows(role, permission string) bool {
	switch permission {
	case PermProjectRead, PermPipelineRead, PermArtifactRead, PermLogsRead, PermProjectStorageRead, PermSecretMetadata:
		return CanReadProject("", role) || role == "owner"
	case PermCancel, PermPlay, PermPipelineRun, PermPipelineRetry, PermProjectStorageWrite, PermPipelineWrite, PermScheduleManage, PermVariableManage:
		return role == "owner" || role == "admin" || role == "write"
	case PermPipelineRunProtected, PermEnvironmentManage, PermSecretManage, PermRunnerManage,
		PermStateRead, PermStateWrite, PermStateManage, PermStateForceUnlock, PermPrivateDataInspect, PermProjectStorageManage,
		PermAuditRead:
		return role == "owner" || role == "admin"
	case PermEnvironmentDeploy, PermEnvironmentApprove:
		return role == "owner" || role == "admin"
	case PermGroupManage, PermMembersManage:
		return role == "owner"
	default:
		return false
	}
}

// Delegable permissions may be granted by a custom role. Secret values are never
// a permission. Runner administration, platform administration, and organization
// ownership stay outside this catalog.
var delegated = []string{
	PermProjectRead, PermPipelineRead, PermPipelineWrite, PermArtifactRead, PermLogsRead,
	PermPipelineRun, PermPipelineRetry, PermCancel, PermPlay, PermPipelineRunProtected,
	PermScheduleManage, PermVariableManage, PermSecretMetadata, PermSecretManage,
	PermEnvironmentManage, PermEnvironmentDeploy, PermEnvironmentApprove,
	PermProjectStorageRead, PermProjectStorageWrite, PermProjectStorageManage, PermPrivateDataInspect,
	PermStateRead, PermStateWrite, PermStateManage, PermStateForceUnlock, PermAuditRead,
}

var projectCatalog = []string{
	PermMembersManage, PermProjectRead, PermPipelineRead, PermPipelineWrite, PermArtifactRead, PermLogsRead,
	PermPipelineRun, PermPipelineRetry, PermCancel, PermPlay, PermPipelineRunProtected,
	PermScheduleManage, PermVariableManage, PermSecretMetadata, PermEnvironmentManage, PermEnvironmentDeploy, PermEnvironmentApprove, PermSecretManage,
	PermProjectStorageRead, PermProjectStorageWrite, PermProjectStorageManage, PermPrivateDataInspect,
	PermStateRead, PermStateWrite, PermStateManage, PermStateForceUnlock, PermAuditRead, PermGroupManage,
}

// Delegated returns a copy of the custom-role catalog.
func Delegated() []string {
	return append([]string(nil), delegated...)
}

// Allows combines additive CI grants with the existing built-in role.
func (p Project) Allows(permission string) bool {
	return RoleAllows(p.Role, permission) || (slices.Contains(delegated, permission) && slices.Contains(p.Permissions, permission)) ||
		(permission == PermGroupManage && slices.Contains(p.Permissions, permission))
}

// ActorAllows evaluates a stored role together with delegated permissions.
func ActorAllows(role string, permissions []string, permission string) bool {
	return Project{Role: role, Permissions: permissions}.Allows(permission)
}

func (p *Project) resolve() {
	var allowed []string
	for _, key := range projectCatalog {
		if p.Allows(key) {
			allowed = append(allowed, key)
		}
	}
	p.Permissions = allowed
}

func appendOrgManage(permissions []string) []string {
	for _, key := range []string{PermMembersManage, PermGroupManage} {
		if !slices.Contains(permissions, key) {
			permissions = append(permissions, key)
		}
	}
	return permissions
}

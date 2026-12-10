package identity

// Permission names follow the existing role model. A platform administrator
// does not bypass an organization. Project write may run a pipeline. Project
// admin may protect a run. Deploying to an environment is a separate grant.
const (
	PermPipelineRun          = "pipeline.run"
	PermPipelineRunProtected = "pipeline.run_protected"
	PermPipelineRetry        = "pipeline.retry"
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
)

// RoleAllows reports whether one organization or project role includes a permission.
// owner and admin are organization roles, and also the folded project role of an
// organization owner or admin. write, read, and admin are project roles.
// Instance administrators are not a role here.
func RoleAllows(role, permission string) bool {
	switch permission {
	case PermProjectStorageRead:
		return CanReadProject("", role) || role == "owner"
	case PermPipelineRun, PermPipelineRetry, PermProjectStorageWrite:
		return role == "owner" || role == "admin" || role == "write"
	case PermPipelineRunProtected, PermEnvironmentManage, PermSecretManage, PermRunnerManage,
		PermStateRead, PermStateWrite, PermStateManage, PermStateForceUnlock, PermPrivateDataInspect, PermProjectStorageManage:
		return role == "owner" || role == "admin"
	case PermEnvironmentDeploy, PermEnvironmentApprove:
		return role == "owner" || role == "admin"
	default:
		return false
	}
}

package identity

import "testing"

func TestRoleAllowsSplitsRunFromDeploy(t *testing.T) {
	if !RoleAllows("write", PermPipelineRun) || !RoleAllows("write", PermPipelineRetry) {
		t.Fatal("a project writer can run and retry")
	}
	if RoleAllows("write", PermPipelineRunProtected) || RoleAllows("write", PermEnvironmentDeploy) || RoleAllows("write", PermSecretManage) {
		t.Fatal("a project writer does not protect a run or deploy by role alone")
	}
	if !RoleAllows("admin", PermPipelineRunProtected) || !RoleAllows("admin", PermEnvironmentDeploy) || !RoleAllows("owner", PermRunnerManage) {
		t.Fatal("organization and project admins keep the existing management permissions")
	}
	if RoleAllows("member", PermPipelineRun) || RoleAllows("read", PermPipelineRetry) || RoleAllows("", PermEnvironmentApprove) {
		t.Fatal("read and empty roles do not run pipelines")
	}
	if RoleAllows("admin", "platform.admin") {
		t.Fatal("unknown permission")
	}
}

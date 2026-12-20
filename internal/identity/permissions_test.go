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
	if RoleAllows("write", PermSecretManage) || RoleAllows("write", PermStateManage) || RoleAllows("write", PermPipelineRunProtected) {
		t.Fatal("a writer must not receive maintainer secrets, state, or protected run")
	}
	if RoleAllows("write", PermGroupManage) || RoleAllows("admin", PermGroupManage) || !RoleAllows("owner", PermGroupManage) {
		t.Fatal("group structure management stays with the organization owner until the org role is applied")
	}
	if RoleAllows("admin", PermMembersManage) || !RoleAllows("owner", PermMembersManage) {
		t.Fatal("project member management is not a project-admin grant")
	}
	manager := Project{Role: "write", Permissions: []string{PermGroupManage}}
	if !manager.Allows(PermGroupManage) || manager.Allows(PermSecretManage) || manager.Allows(PermStateManage) {
		t.Fatal("a group manager keeps developer rights plus structure management")
	}
	custom := Project{Role: "read", Permissions: []string{PermSecretManage, PermPipelineWrite}}
	if !custom.Allows(PermSecretManage) || !custom.Allows(PermPipelineWrite) || custom.Allows(PermRunnerManage) {
		t.Fatal("custom grants stay inside the delegated catalog")
	}
	if slicesContains(Delegated(), PermRunnerManage) || slicesContains(Delegated(), "platform.admin") {
		t.Fatal("system permissions are not delegable")
	}
	if !ActorAllows("read", []string{PermStateRead, PermEnvironmentManage}, PermStateRead) || ActorAllows("read", []string{PermStateRead}, PermStateManage) {
		t.Fatal("delegated permissions must be honored independently of the built-in role")
	}
	resolved := Project{Role: "read", Permissions: []string{PermEnvironmentDeploy, PermEnvironmentApprove, PermAuditRead}}
	resolved.resolve()
	if !resolved.Allows(PermEnvironmentDeploy) || !resolved.Allows(PermEnvironmentApprove) || !resolved.Allows(PermAuditRead) {
		t.Fatalf("resolve dropped delegated permissions: %v", resolved.Permissions)
	}
	if !slicesContains(resolved.Permissions, PermEnvironmentDeploy) || !slicesContains(resolved.Permissions, PermEnvironmentApprove) {
		t.Fatalf("catalog omitted environment grants: %v", resolved.Permissions)
	}
	admin := Project{Role: "admin"}
	admin.resolve()
	if !slicesContains(admin.Permissions, PermEnvironmentDeploy) || !slicesContains(admin.Permissions, PermEnvironmentApprove) || !slicesContains(admin.Permissions, PermAuditRead) {
		t.Fatalf("admin catalog omitted environment or audit grants: %v", admin.Permissions)
	}
	if slicesContains(admin.Permissions, PermMembersManage) || slicesContains(admin.Permissions, PermGroupManage) {
		t.Fatalf("project admin received organization management: %v", admin.Permissions)
	}
	managed := appendOrgManage(admin.Permissions)
	if !slicesContains(managed, PermMembersManage) || !slicesContains(managed, PermGroupManage) {
		t.Fatalf("organization manager lost member or group management: %v", managed)
	}
}

func slicesContains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

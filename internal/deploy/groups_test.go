package deploy

import "testing"

func TestAccessGroupsKeepOrgAndProjectSubjects(t *testing.T) {
	got := accessGroupsFor("member", "read")
	if len(got) != 2 || got[0] != "member" || got[1] != "project:read" {
		t.Fatal(got)
	}
	admin := accessGroups("admin")
	if len(admin) != 2 || admin[0] != "admin" || admin[1] != "project:admin" {
		t.Fatal(admin)
	}
	if groups := accessGroups("write"); len(groups) != 1 || groups[0] != "project:write" {
		t.Fatal(groups)
	}
	if accessGroups("") != nil || accessGroupsFor("", "") != nil {
		t.Fatal("empty role is not a group subject")
	}
}

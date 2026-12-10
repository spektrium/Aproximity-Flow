package identity

// DisableDecision is the result of trying to disable a platform user.
type DisableDecision string

const (
	DisableAllow DisableDecision = "allow"
	DisableSelf  DisableDecision = "self"
	DisableLast  DisableDecision = "last"
)

// DecideDisable protects the last active platform admin and blocks self-disable
// while another admin still exists.
func DecideDisable(actorID, targetID string, targetActiveAdmin bool, otherActiveAdmins int) DisableDecision {
	if targetActiveAdmin && otherActiveAdmins < 1 {
		return DisableLast
	}
	if actorID == targetID {
		return DisableSelf
	}
	return DisableAllow
}

// OwnerChangeDecision protects the last organization owner.
func OwnerChangeDecision(currentRole, nextRole string, ownerCount int) bool {
	if currentRole != "owner" {
		return true
	}
	if nextRole == "owner" {
		return true
	}
	return ownerCount > 1
}

// CanWriteProject allows organization managers and project writers. Read is not enough.
func CanWriteProject(orgRole, projectRole string) bool {
	switch orgRole {
	case "owner", "admin":
		return true
	}
	return projectRole == "admin" || projectRole == "write"
}

// CanReadProject is deny-by-default. Platform admin does not bypass the organization.
func CanReadProject(orgRole, projectRole string) bool {
	switch orgRole {
	case "owner", "admin":
		return true
	}
	return projectRole == "admin" || projectRole == "write" || projectRole == "read"
}

// CanManageOrgMembers reports whether the role may change memberships.
func CanManageOrgMembers(orgRole string) bool {
	return orgRole == "owner" || orgRole == "admin"
}

// CanAssignRole reports whether actorRole may give someone targetRole.
func CanAssignRole(actorRole, targetRole string) bool {
	switch actorRole {
	case "owner":
		return targetRole == "owner" || targetRole == "admin" || targetRole == "member"
	case "admin":
		return targetRole == "member"
	default:
		return false
	}
}

// ProjectRole folds an organization manager role and a direct project grant.
func ProjectRole(orgRole, projectRole string) string {
	switch orgRole {
	case "owner", "admin":
		return orgRole
	default:
		return projectRole
	}
}

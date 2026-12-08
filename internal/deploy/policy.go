package deploy

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
)

// Facts is the evidence the server collected. The pipeline file and the HTTP
// body do not set ProtectedEnv, RunProtected, or CanDeploy.
type Facts struct {
	Proposed           string
	EnvironmentName    string
	EnvironmentFound   bool
	Archived           bool
	ProtectedEnv       bool
	RunProtected       bool
	Trigger            string
	Ref                string
	RefAllowed         bool
	RefsConfigured     bool
	CanDeploy          bool
	ApprovalRequired   bool
	ApprovalState      string
	ApprovalMatches    bool
	Manual             bool
	LockHeldBySelf     bool
	LockHeldByOther    bool
	LockUnknown        bool
	NetworkRequested   string
	NetworkAllowed     bool
	NetworkEnforceable bool
}

// Decision is the next job status. Network is the profile the server will enforce.
type Decision struct {
	Status  string
	Reason  string
	Network string
}

// Decide orders the gates: environment policy, network, approval, manual action, lock, queue.
// Pending and skipped jobs do not take an approval or a lock.
func Decide(f Facts) Decision {
	network := f.NetworkRequested
	untrusted := f.Trigger == "pull_request" || strings.HasPrefix(f.Ref, "refs/pull/")
	if untrusted && f.EnvironmentName != "" {
		return Decision{Status: "failed", Reason: "untrusted_pull_request"}
	}
	if untrusted && (network == "" || network == "standard" || network == "deployment") {
		network = "isolated"
	}
	if f.EnvironmentName != "" {
		switch {
		case !f.EnvironmentFound:
			return Decision{Status: "failed", Reason: "environment_not_found"}
		case f.Archived:
			return Decision{Status: "failed", Reason: "environment_archived"}
		case f.ProtectedEnv && !f.RunProtected:
			return Decision{Status: "failed", Reason: "unprotected_run"}
		case f.RefsConfigured && !f.RefAllowed:
			return Decision{Status: "failed", Reason: "ref_not_allowed"}
		case !f.CanDeploy:
			return Decision{Status: "failed", Reason: "environment_forbidden"}
		}
	}
	if network != "" && (!f.NetworkAllowed || !f.NetworkEnforceable) {
		return Decision{Status: "failed", Reason: "network_profile_not_enforced", Network: network}
	}
	if f.Proposed == "pending" || f.Proposed == "skipped" || f.Proposed == "failed" {
		return Decision{Status: f.Proposed, Reason: "", Network: network}
	}
	if f.ApprovalRequired {
		switch {
		case f.ApprovalState == "rejected":
			return Decision{Status: "approval_rejected", Reason: "approval_rejected", Network: network}
		case f.ApprovalState == "expired":
			return Decision{Status: "approval_expired", Reason: "approval_expired", Network: network}
		case f.ApprovalState != "approved" || !f.ApprovalMatches:
			return Decision{Status: "awaiting_approval", Reason: "awaiting_approval", Network: network}
		}
	}
	if f.Manual && f.Proposed == "manual" {
		return Decision{Status: "manual", Network: network}
	}
	if f.LockUnknown && !f.LockHeldBySelf {
		return Decision{Status: "waiting_lock", Reason: "lock_unknown", Network: network}
	}
	if f.LockHeldByOther && !f.LockHeldBySelf {
		return Decision{Status: "waiting_lock", Reason: "lock_held", Network: network}
	}
	if f.Proposed == "canceled" {
		return Decision{Status: "canceled", Network: network}
	}
	return Decision{Status: "queued", Network: network}
}

// PayloadDigest binds an approval to the plan that was shown to the approver.
func PayloadDigest(environmentID uuid.UUID, jobName, image, sha string, steps []byte) string {
	sum := sha256.New()
	sum.Write([]byte(environmentID.String()))
	sum.Write([]byte{0})
	sum.Write([]byte(jobName))
	sum.Write([]byte{0})
	sum.Write([]byte(image))
	sum.Write([]byte{0})
	sum.Write([]byte(strings.ToLower(sha)))
	sum.Write([]byte{0})
	sum.Write(steps)
	return hex.EncodeToString(sum.Sum(nil))
}

// PolicyRevision changes when the environment rules that governed the approval change.
func PolicyRevision(protected bool, refs []byte, network string, approval, deployment []byte) string {
	sum := sha256.New()
	if protected {
		sum.Write([]byte{1})
	} else {
		sum.Write([]byte{0})
	}
	sum.Write([]byte{0})
	sum.Write(refs)
	sum.Write([]byte{0})
	sum.Write([]byte(network))
	sum.Write([]byte{0})
	sum.Write(approval)
	sum.Write([]byte{0})
	sum.Write(deployment)
	return hex.EncodeToString(sum.Sum(nil))
}

// LockKeys are acquired in sorted order. An environment deployment and a named
// group are two keys. Terraform state is not one of them.
func LockKeys(projectID, environmentID uuid.UUID, group string) []string {
	var keys []string
	if environmentID != uuid.Nil {
		keys = append(keys, "env:"+environmentID.String())
	}
	if group != "" {
		keys = append(keys, "group:"+projectID.String()+":"+group)
	}
	for i := 1; i < len(keys); i++ {
		if keys[i] < keys[i-1] {
			keys[i], keys[i-1] = keys[i-1], keys[i]
		}
	}
	return keys
}

// TerminalResult reports whether the runner confirmed an outcome that releases a lock.
func TerminalResult(result string) bool {
	switch result {
	case "succeeded", "failed", "canceled":
		return true
	default:
		return false
	}
}

package deploy

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
)

// Credential is the material a runner may see after the gate is checked again.
type Credential struct {
	InfrastructurePlan *InfrastructurePlan
	Env                map[string]string  `json:"env,omitempty"`
	Locked             []string           `json:"locked,omitempty"`
	Services           []compiler.Service `json:"services,omitempty"`
	NetworkEnforced    string             `json:"network_enforced,omitempty"`
	JobCA              string             `json:"job_ca,omitempty"`
	HTTPProxy          string             `json:"http_proxy,omitempty"`
	HTTPSProxy         string             `json:"https_proxy,omitempty"`
	NoProxy            string             `json:"no_proxy,omitempty"`
	DNS                []string           `json:"dns,omitempty"`
	KnownHosts         string             `json:"known_hosts,omitempty"`
}

// Environment is one project deployment target. Kind does not set Protected.
type Environment struct {
	Latest               *DeploymentSummary `json:"latest,omitempty"`
	LastSuccess          *DeploymentSummary `json:"last_success,omitempty"`
	ID                   uuid.UUID          `json:"id"`
	ProjectID            uuid.UUID          `json:"project_id"`
	Name                 string             `json:"name"`
	Slug                 string             `json:"slug"`
	Description          string             `json:"description"`
	URL                  string             `json:"url"`
	Kind                 string             `json:"kind"`
	Protected            bool               `json:"protected"`
	AllowedRefs          []string           `json:"allowed_refs"`
	RequiredCapabilities []string           `json:"required_capabilities"`
	NetworkProfile       string             `json:"network_profile"`
	DeploymentPolicy     json.RawMessage    `json:"deployment_policy"`
	ApprovalPolicy       json.RawMessage    `json:"approval_policy"`
	Archived             bool               `json:"archived"`
	CreatedAt            time.Time          `json:"created_at"`
	UpdatedAt            time.Time          `json:"updated_at"`
}

type approvalPolicy struct {
	RequiredCount int      `json:"required_count"`
	Users         []string `json:"users"`
	Groups        []string `json:"groups"`
	PreventSelf   bool     `json:"prevent_self"`
	Separation    bool     `json:"separation_of_duties"`
	TTLSeconds    int      `json:"ttl_seconds"`
}

// Approval is one gate for one job, snapshot, and payload digest.
type Approval struct {
	CanApprove         bool                `json:"can_approve"`
	CanReject          bool                `json:"can_reject"`
	DenyReason         string              `json:"deny_reason,omitempty"`
	ReceivedCount      int                 `json:"received_count"`
	AlreadyDecided     bool                `json:"already_decided,omitempty"`
	EnvironmentName    string              `json:"environment_name,omitempty"`
	InitiatorID        uuid.UUID           `json:"initiator_id,omitempty"`
	InfrastructurePlan *InfrastructurePlan `json:"infrastructure_plan,omitempty"`
	ID                 uuid.UUID           `json:"id"`
	JobID              uuid.UUID           `json:"job_id"`
	PipelineID         uuid.UUID           `json:"pipeline_id"`
	EnvironmentID      uuid.UUID           `json:"environment_id"`
	SnapshotID         uuid.UUID           `json:"snapshot_id,omitempty"`
	CommitSHA          string              `json:"commit_sha"`
	PayloadDigest      string              `json:"payload_digest"`
	RequiredCount      int                 `json:"required_count"`
	Status             string              `json:"status"`
	ExpiresAt          *time.Time          `json:"expires_at,omitempty"`
	CreatedAt          time.Time           `json:"created_at"`
}

// Deployment is one attempt to put a version on an environment.
// Health stays unknown until a configured check runs.
type Deployment struct {
	ID            uuid.UUID  `json:"id"`
	EnvironmentID uuid.UUID  `json:"environment_id"`
	PipelineID    uuid.UUID  `json:"pipeline_id"`
	JobID         uuid.UUID  `json:"job_id"`
	AttemptID     *uuid.UUID `json:"attempt_id,omitempty"`
	CommitSHA     string     `json:"commit_sha"`
	ImageDigest   string     `json:"image_digest"`
	Result        string     `json:"result"`
	Health        string     `json:"health"`
	HealthDetail  string     `json:"health_detail"`
	PreviousID    *uuid.UUID `json:"previous_id,omitempty"`
	URL           string     `json:"url"`
	Kind          string     `json:"kind"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type DeploymentSummary struct {
	PipelineID uuid.UUID `json:"pipeline_id"`
	JobID      uuid.UUID `json:"job_id"`
	CommitSHA  string    `json:"commit_sha"`
	Result     string    `json:"result"`
	CreatedAt  time.Time `json:"created_at"`
}

// Lock is an environment or concurrency-group hold.
type Lock struct {
	ID            uuid.UUID  `json:"id"`
	ProjectID     uuid.UUID  `json:"project_id"`
	Key           string     `json:"lock_key"`
	Kind          string     `json:"kind"`
	EnvironmentID *uuid.UUID `json:"environment_id,omitempty"`
	HolderJobID   *uuid.UUID `json:"holder_job_id,omitempty"`
	PipelineID    *uuid.UUID `json:"pipeline_id,omitempty"`
	JobName       string     `json:"job_name,omitempty"`
	State         string     `json:"state"`
	Reason        string     `json:"reason"`
	AcquiredAt    *time.Time `json:"acquired_at,omitempty"`
}

// JobContext is what the job inspector reads. It is not a second queue.
type JobContext struct {
	Status          string          `json:"status"`
	Reason          string          `json:"reason"`
	EnvironmentID   *uuid.UUID      `json:"environment_id,omitempty"`
	Environment     string          `json:"environment"`
	Network         string          `json:"network"`
	NetworkEnforced string          `json:"network_enforced"`
	Approval        *Approval       `json:"approval,omitempty"`
	Deployment      *Deployment     `json:"deployment,omitempty"`
	Services        json.RawMessage `json:"services"`
}

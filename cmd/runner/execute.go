package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
	"aproximity.dev/flow/internal/modules"
	"aproximity.dev/flow/internal/platform/buildinfo"
	"aproximity.dev/flow/internal/variables"
)

var errLeaseLost = errors.New("assignment ownership could not be confirmed")
var errCancelRequested = errors.New("server requested cancellation")
var errJobTimeout = errors.New("job execution deadline reached")

type execution struct {
	LogFormat       int                  `json:"log_format,omitempty"`
	JobOutputs      map[string]string    `json:"job_outputs,omitempty"`
	Claim           uuid.UUID            `json:"claim"`
	Instance        uuid.UUID            `json:"instance,omitzero"`
	Runner          uuid.UUID            `json:"runner,omitzero"`
	Pipeline        uuid.UUID            `json:"pipeline,omitzero"`
	Job             uuid.UUID            `json:"job,omitzero"`
	Attempt         uuid.UUID            `json:"attempt,omitzero"`
	Lease           uuid.UUID            `json:"lease,omitzero"`
	Epoch           int64                `json:"epoch,omitempty"`
	SecretBootstrap bool                 `json:"secret_bootstrap,omitempty"`
	CaptureMasks    bool                 `json:"capture_masks,omitempty"`
	LaunchIntent    bool                 `json:"launch_intent,omitempty"`
	Deadline        time.Time            `json:"deadline,omitzero"`
	Result          string               `json:"result,omitempty"`
	Acknowledged    bool                 `json:"acknowledged,omitempty"`
	LogSeq          int64                `json:"log_sequence,omitempty"`
	LogOffset       int64                `json:"log_offset,omitempty"`
	LogPending      int                  `json:"log_pending,omitempty"`
	ProjectUploads  map[string]bool      `json:"project_uploads,omitempty"`
	PrivateUploads  map[string]string    `json:"private_uploads,omitempty"`
	Artifacts       []string             `json:"artifacts,omitempty"`
	ArtifactsDone   []string             `json:"artifacts_done,omitempty"`
	ArtifactsSent   bool                 `json:"artifacts_sent,omitempty"`
	Language        string               `json:"language,omitempty"`
	PlanEvidence    string               `json:"plan_evidence,omitempty"`
	PlanResult      string               `json:"plan_result,omitempty"`
	Journal         []executor.StepState `json:"journal,omitempty"`
}

func (e *execution) save(path string) error {
	if err := writePrivateJSON(path, e); err != nil {
		return errors.New("could not persist runner execution state")
	}
	return nil
}

func loadExecution(path string) (*execution, error) {
	data, err := readPrivateLimit(path, 64<<10, true)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("could not read runner execution state")
	}
	var rec execution
	if json.Unmarshal(data, &rec) != nil || rec.Claim == uuid.Nil || rec.LogPending > 32<<10 || rec.LogPending < 0 || rec.LogSeq < 0 || rec.LogOffset < 0 || rec.LogOffset > 8<<20 {
		return nil, errors.New("invalid runner execution state")
	}
	if rec.Attempt != uuid.Nil && (rec.Instance == uuid.Nil || rec.Runner == uuid.Nil || rec.Lease == uuid.Nil || rec.Epoch < 1) {
		return nil, errors.New("incomplete runner assignment state")
	}
	if rec.Result != "" && rec.Result != "succeeded" && rec.Result != "failed" && rec.Result != "canceled" && rec.Result != "unknown" {
		return nil, errors.New("invalid saved job result")
	}
	if len(rec.Journal) > 128 {
		return nil, errors.New("invalid saved job result")
	}
	if len(rec.PlanEvidence) > 1024 || len(rec.ProjectUploads) > compiler.MaxPrivateFiles || len(rec.PrivateUploads) > compiler.MaxPrivateFiles || len(rec.Artifacts) > 20+2*compiler.MaxPrivateFiles || len(rec.ArtifactsDone) > 20+2*compiler.MaxPrivateFiles {
		return nil, errors.New("invalid saved job result")
	}
	for _, path := range append(append([]string{}, rec.Artifacts...), rec.ArtifactsDone...) {
		if err := executor.WorkspacePath(path); err != nil {
			return nil, errors.New("invalid saved job result")
		}
	}
	return &rec, nil
}

func runAgent(signalCtx context.Context, cfg configFile, stderr io.Writer) error {
	lock, err := openRunnerLock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	p, err := newProtocol(cfg)
	if err != nil {
		return err
	}
	defer p.http.CloseIdleConnections()
	if cfg.AllowHTTP && p.server.Scheme == "http" {
		fmt.Fprintln(stderr, "warning: runner credentials travel over cleartext HTTP")
	}
	slog.New(runnerLogHandler(stderr)).Info("runner starting",
		"version", buildinfo.Version, "revision", buildinfo.Revision, "runner_id", cfg.RunnerID,
		"server", cfg.Server, "data_dir", cfg.DataDir, "protocol", engine.CurrentProtocolVersion,
	)
	p.session = uuid.New()
	var heartbeatInterval time.Duration
	if err := retryProtocol(signalCtx, func(ctx context.Context) error {
		var err error
		heartbeatInterval, err = p.heartbeat(ctx, drainRequested(cfg.DataDir))
		return err
	}); err != nil {
		if signalCtx.Err() != nil {
			return nil
		}
		return fmt.Errorf("heartbeat: %s", diagnostic(err))
	}
	workCtx, stopWork := context.WithCancelCause(context.Background())
	defer stopWork(nil)
	var draining atomic.Bool
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-workCtx.Done():
				return
			case <-ticker.C:
				if err := retryProtocol(workCtx, func(ctx context.Context) error {
					interval, err := p.heartbeat(ctx, draining.Load() || drainRequested(cfg.DataDir))
					if err == nil && interval != heartbeatInterval {
						heartbeatInterval = interval
						ticker.Reset(interval)
					}
					if isSessionBusy(err) {
						return errLeaseLost
					}
					return err
				}); err != nil && workCtx.Err() == nil {
					stopWork(fmt.Errorf("heartbeat: %s", diagnostic(err)))
					return
				}
			}
		}
	}()
	graceDone := make(chan struct{})
	go func() {
		defer close(graceDone)
		select {
		case <-workCtx.Done():
			return
		case <-signalCtx.Done():
			draining.Store(true)
		}
		_, _ = p.heartbeat(workCtx, true)
		if waitContext(workCtx, 60*time.Second) == nil {
			stopWork(context.Canceled)
		}
	}()
	defer func() {
		stopWork(nil)
		<-heartbeatDone
		<-graceDone
		if signalCtx.Err() != nil {
			_ = p.mutate(context.Background(), "release", nil, nil)
		}
	}()

	pollCtx, stopPoll := context.WithCancel(signalCtx)
	stopOnWork := context.AfterFunc(workCtx, stopPoll)
	defer func() { stopOnWork(); stopPoll() }()
	path := filepath.Join(cfg.DataDir, "execution.json")
	for pollCtx.Err() == nil {
		rec, err := loadExecution(path)
		if err != nil {
			return err
		}
		if rec == nil {
			if drainRequested(cfg.DataDir) {
				if waitContext(pollCtx, 2*time.Second) != nil {
					break
				}
				continue
			}
			if err := waitDocker(pollCtx, stderr); err != nil {
				break
			}
			rec = &execution{Claim: uuid.New()}
			if err := rec.save(path); err != nil {
				return err
			}
		}
		if cfg.RunnerID != uuid.Nil && rec.Runner != uuid.Nil && cfg.RunnerID != rec.Runner {
			return errors.New("saved assignment belongs to another runner identity")
		}
		if err := processAssignment(pollCtx, workCtx, p, cfg, path, rec, stderr); err != nil {
			if signalCtx.Err() != nil {
				return nil
			}
			if errors.Is(err, errLeaseLost) {
				if quarantineErr := quarantineLostAssignment(cfg, path, rec, stderr); quarantineErr != nil {
					return quarantineErr
				}
			} else {
				return err
			}
		}
		if err := os.Remove(path); err != nil {
			return errors.New("could not clear completed runner state")
		}
	}
	if err := context.Cause(workCtx); err != nil && signalCtx.Err() == nil {
		return err
	}
	return nil
}

func servicePids(value int) string {
	if value <= 0 {
		return ""
	}
	return strconv.Itoa(value)
}

func (p *protocol) heartbeat(ctx context.Context, draining bool) (time.Duration, error) {
	healthy := dockerHealthy(ctx)
	requestCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	var info struct {
		Compatible   bool `json:"compatible"`
		ProtocolMax  int  `json:"protocol_max"`
		Interval     int  `json:"heartbeat_seconds"`
		ModuleABIMax int  `json:"module_abi_max"`
	}
	body := map[string]any{
		"version": buildinfo.Version, "protocol": engine.CurrentProtocolVersion, "draining": draining, "executor_healthy": healthy,
	}
	if abi := p.advertiseABI.Load(); abi > 0 {
		body["module_abi"] = abi
	}
	body["service_abi"] = 1
	err := p.call(requestCtx, "heartbeat", nil, body, true, uuid.Nil, &info)
	if err == nil && info.ModuleABIMax >= 1 {
		p.advertiseABI.Store(int32(min(engine.ModuleABIMax, info.ModuleABIMax)))
	}
	if errors.Is(err, errEmpty) || (err == nil && (!info.Compatible || info.ProtocolMax < engine.CurrentProtocolVersion)) {
		return 0, &responseError{status: 409, code: "unsupported"}
	}
	if err == nil && (info.Interval < 1 || info.Interval > 60) {
		return 0, errors.New("server heartbeat interval is outside the supported range")
	}
	return time.Duration(info.Interval) * time.Second, err
}

func (p *protocol) acquire(ctx context.Context, key uuid.UUID, resume bool) (*engine.Grant, error) {
	query := url.Values{"wait": {"25"}}
	if resume {
		query = url.Values{"resume": {"true"}}
	}
	var grant engine.Grant
	err := p.call(ctx, "acquire", query, nil, true, key, &grant)
	if errors.Is(err, errEmpty) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if grant.InstanceID == uuid.Nil || grant.AttemptID == uuid.Nil || grant.LeaseID == uuid.Nil || grant.RunnerID == uuid.Nil || grant.FencingEpoch < 1 {
		return nil, errors.New("invalid server assignment")
	}
	if grant.Env == nil {
		grant.Env = map[string]string{}
	}
	if grant.SHA != "" {
		grant.Env["AFLOW_SHA"] = grant.SHA
	}
	if grant.SecretScope == nil {
		for name, value := range grant.Secrets {
			grant.Env[name] = value
		}
	}
	for name := range grant.SecretFiles {
		if grant.SecretScope == nil {
			grant.Env[name] = executor.ProjectSecretPath(name)
		}
	}
	return &grant, nil
}

func (p *protocol) mutate(ctx context.Context, path string, body any, dest any) error {
	requestCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	return p.call(requestCtx, path, nil, body, true, uuid.Nil, dest)
}

func processAssignment(pollCtx, workCtx context.Context, p *protocol, cfg configFile, path string, rec *execution, stderr io.Writer) error {
	if rec.LaunchIntent && !rec.Acknowledged && len(rec.Journal) > 0 {
		rec.Language, rec.PlanResult = "3", rec.Result
		rec.Result, rec.Journal = "", nil
	}
	// Older runners could persist success while checkpointing individual uploads.
	if rec.Result == "succeeded" && !rec.Acknowledged && len(rec.Artifacts) > 0 && !rec.ArtifactsSent {
		rec.Result = ""
	}
	if !rec.LaunchIntent && rec.Result == "" {
		rec.LogFormat = 1
	}
	var grant *engine.Grant
	if !rec.LaunchIntent && rec.Result == "" {
		resume := rec.Attempt != uuid.Nil
		claimCtx := pollCtx
		if resume {
			claimCtx = workCtx
		}
		err := retryProtocol(claimCtx, func(ctx context.Context) error {
			var err error
			grant, err = p.acquire(ctx, rec.Claim, resume)
			return err
		})
		if isStale(err) || (err == nil && grant == nil) {
			if resume && rec.Attempt != uuid.Nil {
				return errLeaseLost
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("acquire: %s", diagnostic(err))
		}
		if cfg.RunnerID != uuid.Nil && cfg.RunnerID != grant.RunnerID || resume && (rec.Instance != grant.InstanceID || rec.Attempt != grant.AttemptID || rec.Lease != grant.LeaseID || rec.Epoch != grant.FencingEpoch) {
			return errors.New("server assignment does not match the saved runner state")
		}
		rec.Runner, rec.Attempt, rec.Lease, rec.Epoch = grant.RunnerID, grant.AttemptID, grant.LeaseID, grant.FencingEpoch
		rec.Instance, rec.Pipeline, rec.Job = grant.InstanceID, grant.PipelineID, grant.JobID
		if err := rec.save(path); err != nil {
			return err
		}
		if signalErr := pollCtx.Err(); signalErr != nil && !resume {
			return signalErr
		}
		err = retryProtocol(workCtx, func(ctx context.Context) error {
			return p.mutate(ctx, "start", map[string]any{"attempt_id": rec.Attempt, "fencing_epoch": rec.Epoch}, nil)
		})
		if isStale(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("start: %s", diagnostic(err))
		}
	}
	if rec.Result == "" && rec.LaunchIntent && (rec.CaptureMasks || rec.LogFormat == 0) {
		if err := retryProtocol(workCtx, func(ctx context.Context) error {
			var err error
			grant, err = p.acquire(ctx, rec.Claim, true)
			return err
		}); err != nil {
			if isStale(err) {
				return errLeaseLost
			}
			return fmt.Errorf("credential masks for replay: %s", diagnostic(err))
		}
		if grant == nil {
			return errLeaseLost
		}
		if rec.Instance != grant.InstanceID || rec.Runner != grant.RunnerID || rec.Attempt != grant.AttemptID ||
			rec.Lease != grant.LeaseID || rec.Epoch != grant.FencingEpoch {
			return errors.New("could not confirm credential replay belongs to this assignment")
		}
	}
	owner := executor.Ownership{Instance: rec.Instance, Runner: rec.Runner, Attempt: rec.Attempt, Lease: rec.Lease}
	log := slog.New(slog.NewJSONHandler(stderr, nil)).With(
		"runner_id", rec.Runner, "session_id", p.session, "pipeline_id", rec.Pipeline, "job_id", rec.Job,
		"attempt_id", rec.Attempt, "assignment_id", rec.Lease,
	)
	docker := executor.Docker{Policy: runnerPolicy()}
	if rec.Result == "" {
		if rec.LaunchIntent {
			log.Info("recovering assigned Docker execution")
		} else {
			log.Info("assignment accepted")
			if grant != nil && grant.SystemContext < 1 {
				log.Info("server did not pin the public CI context")
			}
		}
		if err := observeAssignment(workCtx, p, docker, owner, grant, path, rec, stderr); err != nil {
			return err
		}
	}
	if !rec.Acknowledged {
		if rec.LogFormat != 0 {
			file, err := openSpool(cfg.DataDir, rec.Attempt)
			if err != nil {
				return errors.New("could not read pending logs for completed execution")
			}
			err = retryProtocol(workCtx, func(ctx context.Context) error { return uploadLogs(ctx, p, file, rec, path, true) })
			file.file.Close()
			if err != nil {
				if isStale(err) {
					return errLeaseLost
				}
				return fmt.Errorf("log replay: %s; result preserved locally", diagnostic(err))
			}
		} else {
			log.Warn("legacy log spool omitted during recovery")
		}
		finish := func(ctx context.Context) error {
			body := map[string]any{"attempt_id": rec.Attempt, "fencing_epoch": rec.Epoch, "result": rec.Result}
			if rec.Result == "succeeded" && len(rec.JobOutputs) > 0 {
				body["outputs"] = rec.JobOutputs
			}
			return p.mutate(ctx, "finish", body, nil)
		}
		err := retryProtocol(workCtx, finish)
		var response *responseError
		if errors.As(err, &response) && response.code == "invalid_output" {
			log.Warn("server rejected a job output")
			rec.Result, rec.JobOutputs = "failed", nil
			if err := rec.save(path); err != nil {
				return err
			}
			err = retryProtocol(workCtx, finish)
		}
		if isStale(err) {
			return errLeaseLost
		}
		if err != nil {
			return fmt.Errorf("finish: %s; result preserved locally", diagnostic(err))
		}
		rec.Acknowledged = true
		if err := rec.save(path); err != nil {
			return err
		}
		log.Info("terminal result acknowledged", "result", rec.Result)
	}
	cleanupCtx, stop := context.WithTimeout(workCtx, 20*time.Second)
	defer stop()
	if err := docker.CleanupOwned(cleanupCtx, owner); err != nil {
		return errors.New("result acknowledged; Docker cleanup needs attention")
	}
	if err := os.Remove(filepath.Join(cfg.DataDir, rec.Attempt.String()+".log")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not clear acknowledged local log spool")
	}
	if err := os.Remove(stopFile(path, rec.Attempt)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not clear local stop state")
	}
	return nil
}

func observeAssignment(ctx context.Context, p *protocol, docker executor.Docker, owner executor.Ownership, grant *engine.Grant, path string, rec *execution, stderr io.Writer) error {
	var initial engine.Renewal
	var sentAt time.Time
	renewCtx, endRenew := context.WithTimeout(ctx, 25*time.Second)
	err := retryProtocol(renewCtx, func(ctx context.Context) error {
		var err error
		initial, sentAt, err = renew(ctx, p, rec.Lease, rec.Epoch)
		return err
	})
	endRenew()
	if err != nil {
		if isStale(err) {
			return errLeaseLost
		}
		return fmt.Errorf("renew: %s; assignment preserved locally", diagnostic(err))
	}
	if initial.CancelRequested && !rec.LaunchIntent {
		rec.Result = "canceled"
		return rec.save(path)
	}
	runCtx, stopRun := context.WithCancelCause(ctx)
	defer stopRun(nil)
	leaseDone := make(chan struct{})
	go func() {
		defer close(leaseDone)
		maintainLease(runCtx, p, rec.Lease, rec.Epoch, initial, sentAt, stopRun)
	}()
	defer func() { stopRun(nil); <-leaseDone }()
	file, err := openSpool(filepath.Dir(path), rec.Attempt)
	if err != nil {
		return errors.New("could not open durable log spool")
	}
	defer file.file.Close()
	recovering := rec.LaunchIntent
	if !recovering {
		rec.Language = grant.Language
		rec.Deadline = time.Now().Add(time.Duration(grant.TimeoutSeconds) * time.Second)
		prepareCtx, stopPrepare := context.WithDeadline(runCtx, rec.Deadline)
		defer stopPrepare()
		var downloadedFiles []string
		defer func() {
			for _, name := range downloadedFiles {
				os.Remove(name)
			}
		}()
		spec := executor.Spec{AttemptID: rec.Attempt.String(), Image: grant.Image, Repository: grant.Repository, SHA: grant.SHA, Env: grant.Env, SecretFiles: grant.SecretFiles, SecretEnv: grant.Secrets, UseDocker: grant.UseDocker, CheckoutUser: grant.CheckoutUser, CheckoutSecret: grant.CheckoutSecret, Hold: grant.Language == "3", NetworkMode: grant.NetworkEnforced, DNS: append([]string{}, grant.DNS...)}
		for _, service := range grant.Services {
			timeout := time.Duration(service.StartupTimeout) * time.Second
			spec.Services = append(spec.Services, executor.Service{
				Name: service.Name, Image: service.Image, Env: service.Env, SecretNames: service.Secrets, Command: service.Command, Entrypoint: service.Entrypoint,
				HealthCommand: service.HealthCommand, StartupTimeout: timeout, CPUs: service.CPUs, Memory: service.Memory,
				Pids: servicePids(service.Pids), Aliases: service.Aliases,
			})
		}
		if grant.JobCA != "" {
			caPath, err := writeJobTrustFile("aflow-ca-*", grant.JobCA)
			if err != nil {
				return errors.New("could not store the job CA bundle")
			}
			downloadedFiles = append(downloadedFiles, caPath)
			spec.CAPath = caPath
			if spec.Env == nil {
				spec.Env = map[string]string{}
			}
			for _, key := range []string{"SSL_CERT_FILE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "GIT_SSL_CAINFO", "CURL_CA_BUNDLE"} {
				if _, exists := spec.Env[key]; !exists {
					spec.Env[key] = "/etc/ssl/aflow-ca.pem"
				}
			}
		}
		if grant.KnownHosts != "" {
			hostsPath, err := writeJobTrustFile("aflow-known-hosts-*", grant.KnownHosts)
			if err != nil {
				return errors.New("could not store SSH known hosts")
			}
			downloadedFiles = append(downloadedFiles, hostsPath)
			spec.KnownHosts = hostsPath
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		for key, value := range map[string]string{"HTTP_PROXY": grant.HTTPProxy, "HTTPS_PROXY": grant.HTTPSProxy, "NO_PROXY": grant.NoProxy} {
			if value != "" {
				if _, exists := spec.Env[key]; !exists {
					spec.Env[key] = value
				}
			}
		}
		if grant.Language != "3" {
			for _, step := range grant.Steps {
				spec.Steps = append(spec.Steps, executor.Step{Name: step.Name, Run: step.Run})
			}
		}
		rec.Artifacts = append([]string{}, grant.Artifacts...)
		if len(grant.PrivatePublish) > 0 {
			rec.PrivateUploads = make(map[string]string, len(grant.PrivatePublish))
			for _, out := range grant.PrivatePublish {
				rec.Artifacts = append(rec.Artifacts, out.Path)
				rec.PrivateUploads[out.Path] = out.Name
			}
		}
		if len(grant.StoragePublish) > 0 {
			rec.ProjectUploads = make(map[string]bool, len(grant.StoragePublish))
			for _, out := range grant.StoragePublish {
				rec.Artifacts = append(rec.Artifacts, out.Path)
				rec.ProjectUploads[out.Path] = true
			}
		}
		for _, file := range grant.Files {
			downloaded, err := os.CreateTemp("", "aflow-artifact-*")
			if err != nil {
				return errors.New("could not store a downloaded artifact")
			}
			size, err := func() (int64, error) {
				defer downloaded.Close()
				var size int64
				err := retryProtocol(prepareCtx, func(ctx context.Context) error {
					if _, err := downloaded.Seek(0, io.SeekStart); err != nil {
						return err
					}
					if err := downloaded.Truncate(0); err != nil {
						return err
					}
					var err error
					size, err = p.downloadArtifactTo(ctx, rec.Attempt, rec.Epoch, file, downloaded)
					return err
				})
				if err != nil {
					return 0, err
				}
				if _, err := downloaded.Seek(0, io.SeekStart); err != nil {
					return 0, err
				}
				if file.Dotenv {
					if size > 8<<20 {
						return 0, errors.New("dotenv file is too large")
					}
					body, err := io.ReadAll(io.LimitReader(downloaded, size))
					if err != nil {
						return 0, err
					}
					values, err := executor.ParseDotenv(body)
					if err != nil {
						return 0, errors.New("dotenv file is not KEY=VALUE")
					}
					if spec.Env == nil {
						spec.Env = map[string]string{}
					}
					for key, value := range values {
						if _, exists := spec.Env[key]; !exists {
							spec.Env[key] = value
						}
					}
					if _, err := downloaded.Seek(0, io.SeekStart); err != nil {
						return 0, err
					}
				}
				return size, nil
			}()
			if err != nil || size == 0 {
				os.Remove(downloaded.Name())
				if errors.Is(context.Cause(runCtx), errCancelRequested) {
					rec.Result = "canceled"
					return rec.save(path)
				}
				if errors.Is(prepareCtx.Err(), context.DeadlineExceeded) && runCtx.Err() == nil {
					rec.Result = "failed"
					return rec.save(path)
				}
				if err == nil {
					err = errors.New("artifact download was empty")
				}
				return err
			}
			downloadedFiles = append(downloadedFiles, downloaded.Name())
			spec.Files = append(spec.Files, executor.WorkspaceFile{Path: file.Path, From: downloaded.Name(), Size: size, Private: file.Private})
		}
		rec.SecretBootstrap = spec.NeedsSecretBootstrap()
		rec.CaptureMasks = len(grant.Secrets) > 0 || len(grant.SecretFiles) > 0 || grant.CheckoutSecret != ""
		rec.LaunchIntent = true
		if err := rec.save(path); err != nil {
			return err
		}
		if cause := context.Cause(runCtx); errors.Is(cause, errLeaseLost) {
			return errLeaseLost
		}
		renewCtx, endRenew := context.WithTimeout(runCtx, 25*time.Second)
		renewal, _, renewErr := renew(renewCtx, p, rec.Lease, rec.Epoch)
		endRenew()
		if err := preLaunchDecision(renewal, renewErr, errors.Is(context.Cause(runCtx), errLeaseLost)); err != nil {
			if errors.Is(err, errCancelRequested) {
				rec.Result = "canceled"
				return rec.save(path)
			}
			if errors.Is(err, errLeaseLost) {
				return errLeaseLost
			}
			return fmt.Errorf("renew: %s; assignment preserved locally", diagnostic(err))
		}
		possiblyStarted, err := docker.Launch(prepareCtx, owner, spec)
		stopPrepare()
		if err != nil && !possiblyStarted && (runCtx.Err() == nil || errors.Is(context.Cause(runCtx), errCancelRequested)) {
			stopCtx, stop := context.WithTimeout(ctx, 20*time.Second)
			container, stopErr := docker.Stop(stopCtx, owner)
			stop()
			if stopErr != nil {
				return errors.New("Docker could not confirm termination during preparation")
			}
			if container == nil || container.Status == "created" {
				rec.Result = "failed"
				if errors.Is(context.Cause(runCtx), errCancelRequested) {
					rec.Result = "canceled"
				}
				fmt.Fprintln(stderr, "Docker preparation stopped before the job started")
				return rec.save(path)
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "Docker launch did not return success; inspecting the assignment before taking further action")
		}
	}
	if rec.SecretBootstrap {
		checkCtx, stop := context.WithTimeout(ctx, 10*time.Second)
		state, inspectErr := docker.Inspect(checkCtx, owner)
		incomplete := inspectErr == nil && (state == nil || state.Status == "created" ||
			state.Running && !docker.SecretBootstrapReady(checkCtx, owner))
		stop()
		if inspectErr != nil {
			return inspectErr
		}
		if incomplete {
			stopCtx, done := context.WithTimeout(ctx, 20*time.Second)
			_, stopErr := docker.Stop(stopCtx, owner)
			done()
			if stopErr != nil {
				return errors.New("could not stop incomplete credential bootstrap")
			}
			sink := &capture{spool: file, cursor: file.size}
			if _, err := fmt.Fprintln(sink, "Flow: credential staging did not finish. The attempt was stopped before the job started."); err != nil {
				return err
			}
			rec.Result = "failed"
			if errors.Is(context.Cause(runCtx), errCancelRequested) {
				rec.Result = "canceled"
			}
			return rec.save(path)
		}
	}
	dockerLogs := file
	if rec.LogFormat == 0 {
		dockerLogs = nil
	}
	if rec.Language == "3" {
		plan := grant
		if recovering {
			plan = nil
		}
		if err := finishPlan(ctx, runCtx, p, docker, owner, plan, path, rec, file); err != nil {
			return err
		}
		dockerLogs = nil
	}
	captureCtx, stopCapture := context.WithCancel(ctx)
	defer stopCapture()
	stopUpload := startLogUploader(ctx, p, file, rec, path)
	masks := grantMasks(grant)
	container, cause, observeErr := waitContainer(captureCtx, runCtx, docker, owner, dockerLogs, rec.Deadline, stopFile(path, rec.Attempt), stderr, masks)
	uploadErr := stopUpload()
	if observeErr != nil {
		return observeErr
	}
	result := "failed"
	switch {
	case rec.PlanResult != "":
		result = rec.PlanResult
	case errors.Is(cause, errCancelRequested):
		result = "canceled"
	case cause == nil && container.ExitCode == 0:
		result = "succeeded"
	}
	if result == "succeeded" && len(rec.Artifacts) > 0 && !rec.ArtifactsSent {
		for _, artifactPath := range rec.Artifacts {
			if artifactDone(rec.ArtifactsDone, artifactPath) {
				continue
			}
			uploaded, err := os.CreateTemp("", "aflow-upload-*")
			if err != nil {
				return errors.New("could not store an artifact for upload")
			}
			copyFile := docker.CopyFile
			limit := int64(streamLimit)
			privateName := rec.PrivateUploads[artifactPath]
			if privateName != "" || rec.ProjectUploads[artifactPath] {
				copyFile = docker.CopyPrivateFile
				limit = 16 << 20
			}
			err = copyFile(runCtx, owner, artifactPath, uploaded, limit)
			if err != nil {
				uploaded.Close()
				os.Remove(uploaded.Name())
				fmt.Fprintln(stderr, "declared artifact was not a regular workspace file")
				if runCtx.Err() != nil && !errors.Is(context.Cause(runCtx), errCancelRequested) {
					return context.Cause(runCtx)
				}
				result = "failed"
				break
			}
			info, err := uploaded.Stat()
			if err != nil {
				uploaded.Close()
				os.Remove(uploaded.Name())
				return errors.New("could not stat the artifact")
			}
			containsSecret, err := variables.ContainsSecret(io.NewSectionReader(uploaded, 0, info.Size()), masks)
			if err != nil || containsSecret {
				uploaded.Close()
				os.Remove(uploaded.Name())
				if err != nil {
					return errors.New("could not check the artifact for credentials")
				}
				fmt.Fprintln(stderr, "artifact rejected because it contains a credential")
				result = "failed"
				break
			}
			sum, err := fileSHA(uploaded)
			if err != nil {
				uploaded.Close()
				os.Remove(uploaded.Name())
				return errors.New("could not checksum the artifact")
			}
			var evidence string
			if privateName != "" {
				evidence = rec.PlanEvidence
			}
			err = retryProtocol(runCtx, func(ctx context.Context) error {
				return p.uploadArtifact(ctx, rec.Attempt, rec.Epoch, artifactPath, sum, io.NewSectionReader(uploaded, 0, info.Size()), info.Size(), uploadDestination{privateName: privateName, planEvidence: evidence, project: rec.ProjectUploads[artifactPath]})
			})
			uploaded.Close()
			os.Remove(uploaded.Name())
			if err != nil {
				if errors.Is(context.Cause(runCtx), errCancelRequested) {
					break
				}
				if isStale(err) {
					return errLeaseLost
				}
				if runCtx.Err() == nil && artifactRejected(err) {
					fmt.Fprintf(stderr, "artifact rejected: %s\n", diagnostic(err))
					result = "failed"
					break
				}
				return fmt.Errorf("artifact upload: %s", diagnostic(err))
			}
			rec.ArtifactsDone = append(rec.ArtifactsDone, artifactPath)
			if err := rec.save(path); err != nil {
				return err
			}
		}
		if errors.Is(context.Cause(runCtx), errCancelRequested) {
			result = "canceled"
		}
		if result == "succeeded" {
			rec.ArtifactsSent = true
		}
	}
	rec.Result = result
	if err := rec.save(path); err != nil {
		return err
	}
	if uploadErr != nil {
		if isStale(uploadErr) {
			return errLeaseLost
		}
		return errors.New("log delivery failed; local logs and result were preserved")
	}
	return nil
}

func stopFile(path string, attempt uuid.UUID) string {
	return filepath.Join(filepath.Dir(path), attempt.String()+".stop")
}

func finishPlan(parent, leased context.Context, p *protocol, docker executor.Docker, owner executor.Ownership, grant *engine.Grant, path string, rec *execution, file *spool) error {
	if rec.PlanResult == "" {
		result := "unknown"
		if version3Plan(grant, rec) {
			planCtx, stopPlan := context.WithDeadline(leased, rec.Deadline)
			finalCtx, stopFinal := context.WithCancel(parent)
			stopOnLease := context.AfterFunc(leased, func() {
				if !errors.Is(context.Cause(leased), errCancelRequested) {
					stopFinal()
				}
			})
			sink := &capture{spool: file, cursor: file.size}
			log := variables.NewRedactor(sink, grantMasks(grant))
			secretPaths := make(map[string]string, len(grant.SecretFiles))
			for name := range grant.SecretFiles {
				secretPaths[name] = executor.ProjectSecretPath(name)
			}
			stopUpload := startLogUploader(leased, p, file, rec, path)
			report := executor.RunPlan(planCtx, &executor.JobContainer{Docker: docker, Owner: owner}, executor.Plan{
				Steps: grant.Steps, JobOutputDecls: grant.JobOutputDecls, NeedsOutputs: grant.NeedsOutputs, Env: grant.Env, Inputs: grant.Inputs, Matrix: grant.Matrix, Locked: lockedSet(grant.Locked), Shell: grant.Shell, Workdir: grant.Workdir,
				SummarizePlan: grant.PlanProducer, ApprovedPlan: grant.ApprovedPlanReport,
				FinallyTimeout: time.Duration(grant.FinallyTimeoutSeconds) * time.Second,
				Secrets:        grantSecrets(grant), ShellCredentials: grant.Secrets, SecretScope: grant.SecretScope, SecretPaths: secretPaths, CredentialMasks: grantMasks(grant), SecretErrors: grant.SecretErrors, Log: log, FinalContext: finalCtx,
			})
			stopOnLease()
			stopFinal()
			timedOut := errors.Is(planCtx.Err(), context.DeadlineExceeded)
			stopPlan()
			if report.Error != "" {
				fmt.Fprintln(log, report.Error)
			}
			flushErr := log.Flush()
			// Join before writing result fields to the execution journal. Its pending
			// chunk may already have reached the server and is replayed on final upload.
			_ = stopUpload()
			if err := flushErr; err != nil {
				return err
			}
			if sink.err != nil {
				return sink.err
			}
			result = report.Status
			rec.JobOutputs = report.JobOutputs
			for _, step := range report.Records {
				if evidence := step.Outputs[modules.PlanEvidenceOutput]; evidence != "" {
					rec.PlanEvidence = evidence
				}
			}
			if timedOut && result == "canceled" {
				result = "failed"
			}
		}
		rec.PlanResult = result
		if err := rec.save(path); err != nil {
			return err
		}
	}
	if cause := context.Cause(leased); cause != nil && !errors.Is(cause, errCancelRequested) {
		return cause
	}
	stopCtx, stop := context.WithTimeout(parent, 20*time.Second)
	defer stop()
	container, err := docker.Inspect(stopCtx, owner)
	if err != nil || container == nil || !container.Running {
		return err
	}
	if err := docker.ReleaseHold(stopCtx, owner); err != nil {
		_, err = docker.Stop(stopCtx, owner)
		return err
	}
	return nil
}

func waitContainer(parent, leased context.Context, docker executor.Docker, owner executor.Ownership, file *spool, deadline time.Time, stopPath string, stderr io.Writer, masks []string) (executor.Container, error, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var captureDone chan error
	defer func() {
		cancel()
		if captureDone != nil {
			<-captureDone
		}
	}()
	var stopReason error
	if raw, err := readPrivateLimit(stopPath, 32, true); err == nil {
		switch string(raw) {
		case "cancel":
			stopReason = errCancelRequested
		case "timeout":
			stopReason = errJobTimeout
		default:
			return executor.Container{}, nil, errors.New("invalid saved stop reason")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return executor.Container{}, nil, errors.New("could not read saved stop reason")
	}
	for {
		cause := context.Cause(leased)
		if cause != nil && !errors.Is(cause, errCancelRequested) {
			if errors.Is(cause, errLeaseLost) {
				stopCtx, stop := context.WithTimeout(context.Background(), 20*time.Second)
				observed, stopErr := docker.Stop(stopCtx, owner)
				stop()
				if stopErr != nil || (observed != nil && observed.Running) {
					return executor.Container{}, cause, errors.New("assignment ownership could not be confirmed and Docker could not stop the job")
				}
			}
			return executor.Container{}, cause, cause
		}
		inspectCtx, stop := context.WithTimeout(ctx, 8*time.Second)
		container, err := docker.Inspect(inspectCtx, owner)
		stop()
		if err != nil {
			if errors.Is(err, executor.ErrResourceOwnership) {
				return executor.Container{}, nil, err
			}
			if waitContext(ctx, 2*time.Second) != nil {
				return executor.Container{}, nil, ctx.Err()
			}
			continue
		}
		if container == nil || (container.Status != "exited" && !container.Running) {
			return executor.Container{}, nil, errors.New("Docker cannot confirm the command outcome; assignment preserved without restarting it")
		}
		if file != nil && captureDone == nil {
			captureDone = make(chan error, 1)
			go func(done chan error, resource executor.Container) {
				sink := &capture{spool: file}
				redactor := variables.NewRedactor(sink, masks)
				err := docker.Stream(ctx, resource, redactor)
				if err == nil {
					err = redactor.Flush()
				}
				if sink.err != nil {
					err = sink.err
				}
				done <- err
			}(captureDone, *container)
		}
		if container.Running && (stopReason != nil || cause != nil || time.Now().After(deadline)) {
			if stopReason == nil {
				stopReason = errJobTimeout
				value := "timeout"
				if errors.Is(cause, errCancelRequested) {
					stopReason, value = errCancelRequested, "cancel"
				}
				if err := writePrivate(stopPath, []byte(value)); err != nil {
					return executor.Container{}, nil, errors.New("could not persist job stop reason")
				}
			}
			stopCtx, stop := context.WithTimeout(ctx, 20*time.Second)
			observed, stopErr := docker.Stop(stopCtx, owner)
			stop()
			if stopErr != nil || observed == nil || observed.Status != "exited" {
				return executor.Container{}, stopReason, errors.New("Docker could not confirm termination; assignment preserved")
			}
			container = observed
		}
		if container.Status == "exited" {
			if captureDone == nil {
				return *container, stopReason, nil
			}
			select {
			case err := <-captureDone:
				captureDone = nil
				if err != nil {
					return executor.Container{}, stopReason, errors.New("Docker log capture failed; local execution was preserved")
				}
			case <-ctx.Done():
				return executor.Container{}, nil, ctx.Err()
			case <-time.After(15 * time.Second):
				return executor.Container{}, nil, errors.New("Docker log drain timed out")
			}
			return *container, stopReason, nil
		}
		select {
		case <-ctx.Done():
			return executor.Container{}, nil, ctx.Err()
		case err := <-captureDone:
			captureDone = nil
			if errors.Is(err, errSpoolUnavailable) {
				return executor.Container{}, nil, errors.New("local log spool unavailable; Docker execution was preserved")
			}
			fmt.Fprintln(stderr, "Docker log stream interrupted; replaying from the durable prefix")
			if err := waitContext(ctx, time.Second); err != nil {
				return executor.Container{}, nil, err
			}
		case <-time.After(time.Second):
		}
	}
}

func preLaunchDecision(renewal engine.Renewal, renewErr error, leaseLost bool) error {
	if leaseLost || isStale(renewErr) {
		return errLeaseLost
	}
	if renewErr != nil {
		return renewErr
	}
	if renewal.CancelRequested {
		return errCancelRequested
	}
	return nil
}

func renew(ctx context.Context, p *protocol, lease uuid.UUID, epoch int64) (engine.Renewal, time.Time, error) {
	var value engine.Renewal
	start := time.Now()
	err := p.mutate(ctx, "renew", map[string]any{"lease_id": lease, "fencing_epoch": epoch}, &value)
	if err == nil && value.TTLSeconds <= 0 {
		err = errors.New("server response is missing lease duration")
	}
	return value, start, err
}

func maintainLease(ctx context.Context, p *protocol, lease uuid.UUID, epoch int64, last engine.Renewal, start time.Time, stop context.CancelCauseFunc) {
	deadline := start.Add(time.Duration(last.TTLSeconds) * time.Second)
	if last.CancelRequested {
		stop(errCancelRequested)
		return
	}
	for waitContext(ctx, min(2*time.Second, time.Until(deadline))) == nil {
		if !deadline.After(time.Now()) {
			stop(errLeaseLost)
			return
		}
		requestCtx, finish := context.WithDeadline(ctx, deadline)
		value, sent, err := renew(requestCtx, p, lease, epoch)
		finish()
		if err != nil {
			if !temporary(err) || isSessionBusy(err) {
				stop(errLeaseLost)
				return
			}
			continue
		}
		if value.CancelRequested {
			stop(errCancelRequested)
			return
		}
		deadline = sent.Add(time.Duration(value.TTLSeconds) * time.Second)
	}
}

// version3Plan reports whether this assignment still has to run its version 3
// steps. A recovered launch has no grant: the container is already running,
// and reading the grant would crash the runner.
func version3Plan(grant *engine.Grant, rec *execution) bool {
	return grant != nil && grant.Language == "3" && rec != nil && rec.Result == ""
}

func lockedSet(keys []string) map[string]struct{} {
	out := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		out[key] = struct{}{}
	}
	return out
}

func grantMasks(grant *engine.Grant) []string {
	if grant == nil {
		return nil
	}
	values := make([]string, 0, len(grant.Secrets)+len(grant.SecretFiles)+1)
	for _, value := range grant.Secrets {
		values = append(values, value)
	}
	for _, value := range grant.SecretFiles {
		values = append(values, value)
	}
	return append(append(values, grant.LogMasks...), grant.CheckoutSecret)
}

func grantSecrets(grant *engine.Grant) map[string]string {
	names := map[string]struct{}{}
	var walk func(steps []compiler.Step)
	walk = func(steps []compiler.Step) {
		for _, step := range steps {
			for _, ref := range step.SecretRefs {
				names[ref.Name] = struct{}{}
			}
			walk(step.Children)
		}
	}
	walk(grant.Steps)
	out := map[string]string{}
	for name := range names {
		if grant.TypedSecrets {
			if value, ok := grant.Secrets[name]; ok {
				out[name] = value
			} else if value, ok := grant.SecretFiles[name]; ok {
				// Built-ins that expect credentials receive the original bytes.
				// Shell steps receive the separately materialized file path.
				out[name] = value
			}
		} else if value, ok := grant.Env[name]; ok {
			out[name] = value
		}
	}
	return out
}

func isSessionBusy(err error) bool {
	var response *responseError
	return errors.As(err, &response) && response.code == "runner_session_busy"
}

func isStale(err error) bool {
	var response *responseError
	return errors.As(err, &response) && response.code == "stale"
}

func retryProtocol(ctx context.Context, fn func(context.Context) error) error {
	for delay := time.Second; ; delay = min(60*time.Second, 2*delay) {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := fn(ctx)
		if err == nil || !temporary(err) {
			return err
		}
		wait := delay/2 + time.Duration(rand.Int64N(int64(delay/2)))
		var response *responseError
		if errors.As(err, &response) {
			wait = max(wait, response.wait)
		}
		if err := waitContext(ctx, wait); err != nil {
			return err
		}
	}
}

func waitContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(max(0, delay))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func waitDocker(ctx context.Context, stderr io.Writer) error {
	for attempt := 0; ; attempt++ {
		if dockerHealthy(ctx) {
			return nil
		}
		if attempt == 0 {
			fmt.Fprintln(stderr, "Docker is unavailable; waiting before requesting an assignment")
		}
		if err := waitContext(ctx, 10*time.Second); err != nil {
			return err
		}
	}
}

func dockerHealthy(ctx context.Context) bool {
	probe, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	return exec.CommandContext(probe, "docker", "info", "--format", "{{.ServerVersion}}").Run() == nil
}

// writeJobTrustFile stores public trust material the job must read.
// Job containers drop capabilities, so an owner-only file is unreadable even to root.
func writeJobTrustFile(pattern, body string) (string, error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	name := file.Name()
	if _, err := file.WriteString(body); err != nil {
		file.Close()
		os.Remove(name)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

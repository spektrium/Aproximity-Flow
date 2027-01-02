package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/buildinfo"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/secretbridge"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/server"
	"aproximity.dev/flow/internal/tfstate"
	"aproximity.dev/flow/internal/variables"
)

const helpText = `Aproximity Flow server

Usage:
  aproximity-server
  aproximity-server migrate up
  aproximity-server migrate status
  aproximity-server migrate down --yes
  aproximity-server recover --username NAME --yes
  aproximity-server ready
  aproximity-server --version
  aproximity-server --help

The process listens on AFLOW_HTTP_ADDR and connects with AFLOW_DATABASE_URL.
migrate down rolls back exactly one migration and requires --yes.
recover replaces one password, revokes that user's sessions, and prints the new password once.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Environ()))
}

func run(args []string, stdout, stderr io.Writer, environ []string) int {
	if len(args) == 0 {
		return serve(stdout, stderr, environ)
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, helpText)
		return 0
	case "--version", "version":
		fmt.Fprintln(stdout, buildinfo.Version)
		return 0
	case "migrate":
		return migrateCommand(args[1:], stdout, stderr, environ)
	case "recover":
		return recoverCommand(args[1:], stdout, stderr, environ)
	case "ready":
		return readyCommand(environ)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], helpText)
		return 2
	}
}

func readyCommand(environ []string) int {
	addr := ":8080"
	for _, entry := range environ {
		if value, ok := strings.CutPrefix(entry, "AFLOW_HTTP_ADDR="); ok && value != "" {
			addr = value
		}
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/readyz", nil)
	if err != nil {
		return 1
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func migrateCommand(args []string, stdout, stderr io.Writer, environ []string) int {
	direction, yes, err := parseMigrateArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		fmt.Fprint(stderr, helpText)
		return 2
	}
	cfg, err := config.Load(environ)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	files, err := db.MigrationFS(cfg.MigrationsDir)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	switch direction {
	case "up":
		if err := db.Up(ctx, cfg.DatabaseURL, files); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1
		}
		fmt.Fprintln(stdout, "migrations applied")
	case "down":
		if !yes {
			fmt.Fprintln(stderr, "migrate down rolls back one migration; repeat with --yes")
			return 2
		}
		if err := db.Down(ctx, cfg.DatabaseURL, files); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1
		}
		fmt.Fprintln(stdout, "rolled back one migration")
	case "status":
		rows, err := db.List(ctx, cfg.DatabaseURL, files)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1
		}
		if len(rows) == 0 {
			fmt.Fprintln(stdout, "no migrations")
			return 0
		}
		for _, row := range rows {
			state := "pending"
			if row.Applied {
				state = "applied"
			}
			fmt.Fprintf(stdout, "%d %s %s\n", row.Version, state, row.Name)
		}
	default:
		fmt.Fprintf(stderr, "unknown migrate command %q\n", direction)
		return 2
	}
	return 0
}

func parseMigrateArgs(args []string) (string, bool, error) {
	if len(args) == 0 {
		return "", false, errors.New("migrate requires up, down, or status")
	}
	direction := args[0]
	switch direction {
	case "up", "down", "status":
	default:
		return "", false, fmt.Errorf("unknown migrate command %q", direction)
	}
	yes := false
	for _, arg := range args[1:] {
		switch arg {
		case "--yes":
			yes = true
		default:
			return "", false, fmt.Errorf("unknown argument %q", arg)
		}
	}
	if direction != "down" && yes {
		return "", false, errors.New("--yes is only valid for migrate down")
	}
	return direction, yes, nil
}

func serve(stdout, stderr io.Writer, environ []string) int {
	cfg, err := config.Load(environ)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	log := newLogger(cfg.LogLevel, stdout)
	files, err := db.MigrationFS(cfg.MigrationsDir)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	webRoot, err := server.OpenWebRoot(cfg.WebDir)
	if err != nil {
		fmt.Fprintln(stderr, "AFLOW_WEB_DIR is not a directory")
		return 1
	}
	if webRoot != nil {
		defer webRoot.Close()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AutoMigrate {
		migrateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err = retry(migrateCtx, time.Second, func() error {
			return db.Up(migrateCtx, cfg.DatabaseURL, files)
		})
		cancel()
		if err != nil {
			log.Error("automatic migration failed", "database", config.RedactDatabaseURL(cfg.DatabaseURL), "error", err.Error())
			return 1
		}
		log.Info("migrations applied", "database", config.RedactDatabaseURL(cfg.DatabaseURL))
	}

	pool, err := db.OpenPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database pool failed", "database", config.RedactDatabaseURL(cfg.DatabaseURL), "error", err.Error())
		return 1
	}
	defer pool.Close()
	checkCtx, finishCheck := context.WithTimeout(ctx, 10*time.Second)
	schemaVersion, err := health.NewPGStore(pool).SchemaVersion(checkCtx)
	finishCheck()
	if err != nil || schemaVersion != db.RequiredSchema {
		log.Error("incompatible or unreadable database schema", "schema_version", schemaVersion, "required", db.RequiredSchema)
		return 1
	}

	accounts, err := identity.NewService(pool, cfg.BootstrapToken, cfg.SessionTTL, cfg.RememberTTL)
	if err != nil {
		log.Error("identity setup failed", "error", err.Error())
		return 1
	}
	ensureCtx, finishEnsure := context.WithTimeout(ctx, 10*time.Second)
	if err := accounts.EnsureDefaultOrganization(ensureCtx); err != nil {
		finishEnsure()
		log.Error("default organization setup failed", "error", err.Error())
		return 1
	}
	finishEnsure()
	queue := &engine.Store{Pool: pool, Accounts: accounts, LeaseFor: cfg.RunnerLeaseTTL, HeartbeatFor: cfg.RunnerHeartbeatTTL, HeartbeatEvery: cfg.RunnerHeartbeatInterval, PublicURL: cfg.PublicURL}
	deployments := &deploy.Service{Pool: pool, Accounts: accounts, Key: cfg.CredentialKey}
	queue.Deploy = deployments
	deployments.Settle = queue.SettleApproval
	connections := &git.Store{AsyncDeliveries: true, Pool: pool, Accounts: accounts, Engine: queue, Key: cfg.CredentialKey, Allow: cfg.GitAllow, PublicURL: cfg.PublicURL}
	queue.Changed = connections.Publish
	queue.Checkout = connections.CheckoutMaterial
	queue.Resolve = connections.ResolveRef
	queue.Contains = connections.ContainsCommit
	documents := &compiler.Store{Pool: pool, Accounts: accounts}
	connections.Documents = documents
	queue.Documents = documents
	queue.ReadFile = connections.ReadPipelineFile
	catalog := &distribution.Service{
		Pool: pool, Env: distribution.Env{
			DistributionURL: cfg.RunnerDistributionURL, ManifestURL: cfg.RunnerManifestURL, Channel: cfg.RunnerReleaseChannel,
			Image: cfg.RunnerImage, Registry: cfg.RunnerRegistry,
			APTURL: cfg.RunnerAPTURL, APTDistribution: cfg.RunnerAPTDistribution, APTComponent: cfg.RunnerAPTComponent,
			APTKeyURL: cfg.RunnerAPTKeyURL, APTFingerprint: cfg.RunnerAPTFingerprint, APTPackage: cfg.RunnerAPTPackage,
			Insecure: cfg.RunnerDistributionHTTP, InsecureSet: cfg.RunnerDistributionHTTPSet,
			Token: cfg.RunnerDistributionToken, CAFile: cfg.RunnerDistributionCA,
			PublicCatalog: cfg.PublicRunnerCatalog, PublicCatalogSet: cfg.PublicRunnerCatalogSet,
		},
		Key: cfg.CredentialKey, PublicKey: cfg.RunnerSigningKey, PublicURL: cfg.PublicURL,
		ServerVersion: buildinfo.Version, Protocol: engine.CurrentProtocolVersion, ModuleABIMax: engine.ModuleABIMax,
	}
	filesRoot, err := artifacts.OpenDir(cfg.ArtifactDir)
	if err != nil {
		log.Error("artifact directory failed", "error", err.Error())
		return 1
	}
	defer filesRoot.Close()
	blobs := &artifacts.Store{CacheKeep: cfg.CacheKeep, PrivateKeep: cfg.PrivateKeep, ProjectHistoryKeep: cfg.ProjectHistoryKeep, PrivateKey: cfg.CredentialKey, PreviousPrivateKeys: cfg.PreviousStateKeys, Pool: pool, Accounts: accounts, Root: filesRoot, MaxStream: cfg.ArtifactMaxBytes, MaxProject: cfg.ArtifactQuota, Backend: cfg.StorageBackend}
	if cfg.S3Endpoint != "" {
		remote, err := artifacts.OpenS3(cfg.S3Endpoint, cfg.S3Bucket, cfg.S3Region, cfg.S3Prefix, cfg.S3AccessKey, cfg.S3SecretKey, cfg.S3CAFile, cfg.S3PathStyle)
		if err != nil {
			log.Error("s3 storage setup failed", "error", err.Error())
			return 1
		}
		blobs.Remote = remote
	}
	queue.PrivateDataEnabled = len(blobs.PrivateKey) == 32
	states := &tfstate.Store{Pool: pool, Accounts: accounts, Key: cfg.CredentialKey, EncryptionKey: cfg.StateEncryptionKey, PreviousEncryptionKeys: cfg.PreviousStateKeys, HistoryKeep: cfg.StateHistoryKeep, Local: filesRoot.Blobs(), Backend: cfg.StorageBackend}
	if blobs.Remote != nil {
		states.Remote = blobs.Remote
	}
	if err := filesRoot.Blobs().SweepTemps(time.Now().Add(-time.Hour)); err != nil {
		log.Warn("temporary storage sweep skipped", "error", err.Error())
	}
	if err := blobs.Sweep(ctx); err != nil {
		log.Warn("artifact sweep skipped", "error", err.Error())
	}
	queue.ManagedStateEnv = func(ctx context.Context, attempt uuid.UUID, name string) (map[string]string, error) {
		return states.AttemptEnvironment(ctx, attempt, name, cfg.PublicURL)
	}
	providers := &secretprovider.Store{Pool: pool, Accounts: accounts, Key: cfg.CredentialKey, Metrics: &secretprovider.Metrics{}}
	projectVariables := &variables.Store{Pool: pool, Accounts: accounts, Key: cfg.CredentialKey, External: secretbridge.Resolver{Store: providers}, AdditionalLogMasks: func(ctx context.Context, attempt uuid.UUID) ([]string, error) {
		masks, err := deployments.LogMasks(ctx, attempt)
		if err != nil {
			return nil, err
		}
		stateMasks, err := states.AttemptMasks(ctx, attempt)
		return append(masks, stateMasks...), err
	}}
	queue.AttemptEnvironment = projectVariables.ForAttempt
	queue.AttemptClosed = providers.ForgetAttempt
	queue.OutputMasks = func(ctx context.Context, tx pgx.Tx, attempt uuid.UUID) ([]string, error) {
		projectMasks, err := projectVariables.ProjectLogMasks(ctx, tx, attempt)
		if err != nil {
			return nil, err
		}
		environmentMasks, err := deployments.LogMasksQuery(ctx, tx, attempt)
		if err != nil {
			return nil, err
		}
		stateMasks, err := states.AttemptMasksQuery(ctx, tx, attempt)
		if err != nil {
			return nil, err
		}
		externalMasks, err := providers.DeliveryMasks(ctx, attempt)
		if err != nil {
			return nil, err
		}
		return append(append(append(projectMasks, environmentMasks...), stateMasks...), externalMasks...), nil
	}
	spool := &logs.Store{Pool: pool, Accounts: accounts, Redact: func(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error) {
		out, err := projectVariables.Redact(ctx, attemptID, payload)
		if errors.Is(err, variables.ErrUnavailable) {
			return nil, logs.ErrUnavailable
		}
		return out, err
	}, RedactStored: func(ctx context.Context, attemptID uuid.UUID, payload []byte) ([]byte, error) {
		out, err := projectVariables.RedactStored(ctx, attemptID, payload)
		if errors.Is(err, variables.ErrUnavailable) {
			return nil, logs.ErrUnavailable
		}
		return out, err
	}}
	sweepExecutions(ctx, queue, log)
	recoveryCtx, stopRecovery := context.WithCancel(ctx)
	recoveryDone := make(chan struct{})
	deliveriesDone := make(chan struct{})
	go func() { defer close(deliveriesDone); connections.RunDeliveries(recoveryCtx, log) }()
	defer func() {
		stopRecovery()
		<-recoveryDone
		<-deliveriesDone
	}()
	go listenQueue(recoveryCtx, pool, queue, log)
	go func() {
		defer close(recoveryDone)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		var lastSchedule, lastStateSweep time.Time
		for {
			select {
			case <-recoveryCtx.Done():
				return
			case <-ticker.C:
				sweepExecutions(recoveryCtx, queue, log)
				if states.Enabled() && time.Since(lastStateSweep) >= time.Minute {
					lastStateSweep = time.Now()
					sweepCtx, cancel := context.WithTimeout(recoveryCtx, 3*time.Second)
					if err := blobs.Sweep(sweepCtx); err != nil {
						log.Warn("blob sweep deferred", "error", err.Error())
					}
					if err := states.Sweep(sweepCtx); err != nil {
						log.Warn("state sweep deferred", "error", err.Error())
					}
					if err := blobs.SweepPrivate(sweepCtx); err != nil {
						log.Warn("private data sweep deferred", "error", err.Error())
					}
					if err := blobs.SweepProjectStorage(sweepCtx); err != nil {
						log.Warn("project storage sweep deferred", "error", err.Error())
					}
					cancel()
				}
				if time.Since(lastSchedule) >= 20*time.Second {
					lastSchedule = time.Now()
					queue.TickSchedules(recoveryCtx, log)
				}
			}
		}
	}()
	var draining atomic.Bool
	draining.Store(cfg.RunnerMaintenance)
	handler := server.NewHandler(server.Options{
		Config:    cfg,
		Logger:    log,
		Store:     health.NewPGStore(pool),
		Version:   buildinfo.Version,
		Draining:  &draining,
		WebRoot:   webRoot,
		Identity:  &identity.Handler{Service: accounts, Log: log, Secure: cfg.Environment == config.EnvProduction},
		Compiler:  &compiler.Handler{Store: documents, Log: log, Git: gitDocuments{connections}},
		Engine:    &engine.Handler{Store: queue, Log: log, PublicURL: cfg.PublicURL, Draining: &draining, AllowHTTP: cfg.RunnerAllowHTTP},
		Logs:      &logs.Handler{Store: spool, Log: log},
		Git:       &git.Handler{Store: connections, Log: log},
		Variables: &variables.Handler{Store: projectVariables, Log: log},
		Providers: &secretprovider.Handler{Store: providers, Log: log},
		States:    &tfstate.Handler{Store: states},
		Artifacts: &artifacts.Handler{Store: blobs, Log: log, StreamTimeout: cfg.StreamTimeout},
		Deployments: &deploy.Handler{Store: deployments, Log: log, Launch: func(ctx context.Context, actor, environmentID, deploymentID uuid.UUID, requestID string) (uuid.UUID, error) {
			run, err := queue.Rollback(ctx, actor, environmentID, deploymentID, requestID)
			if errors.Is(err, engine.ErrConfirmUnknown) || errors.Is(err, engine.ErrConflict) {
				return uuid.Nil, deploy.ErrConflict
			}
			if errors.Is(err, identity.ErrForbidden) {
				return uuid.Nil, deploy.ErrForbidden
			}
			if errors.Is(err, engine.ErrNotFound) {
				return uuid.Nil, deploy.ErrNotFound
			}
			return run.ID, err
		}},
		Distribution: &distribution.Handler{Service: catalog, Accounts: accounts, Log: log, Authenticate: func(r *http.Request) error {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || strings.TrimSpace(token) == "" {
				return errors.New("unauthenticated")
			}
			return queue.AuthenticateRunner(r.Context(), strings.TrimSpace(token))
		}},
	})
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Environment, "version", buildinfo.Version, "web", cfg.WebDir != "")
		err := httpServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		log.Error("server stopped", "error", err.Error())
		return 1
	case <-ctx.Done():
		log.Info("shutdown requested")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := shutdown(shutdownCtx, httpServer, &draining); err != nil {
		log.Error("shutdown failed", "error", err.Error())
		return 1
	}
	log.Info("shutdown complete")
	return 0
}

func sweepExecutions(ctx context.Context, queue *engine.Store, log *slog.Logger) {
	sweepCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if lost, err := queue.Recover(sweepCtx); err != nil && ctx.Err() == nil {
		log.Warn("lease recovery failed", "error", err.Error())
	} else if lost > 0 {
		log.Info("expired leases settled", "count", lost)
	}
	if offline, err := queue.Sweep(sweepCtx); err != nil && ctx.Err() == nil {
		log.Warn("runner sweep failed", "error", err.Error())
	} else if offline > 0 {
		log.Info("runner heartbeat expired", "count", offline)
	}
	if err := queue.ExpireApprovals(sweepCtx); err != nil && ctx.Err() == nil {
		log.Warn("approval expiry failed", "error", err.Error())
	}
}

func listenQueue(ctx context.Context, pool *pgxpool.Pool, queue *engine.Store, log *slog.Logger) {
	for ctx.Err() == nil {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			return
		}
		if _, err := conn.Exec(ctx, `LISTEN aflow_queue`); err != nil {
			conn.Release()
			log.Warn("queue notification listen failed", "error", err.Error())
			return
		}
		for ctx.Err() == nil {
			wait, cancel := context.WithTimeout(ctx, 30*time.Second)
			_, err := conn.Conn().WaitForNotification(wait)
			cancel()
			if ctx.Err() != nil {
				conn.Release()
				return
			}
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				conn.Release()
				break
			}
			if err == nil {
				sweepExecutions(ctx, queue, log)
			}
		}
	}
}

func shutdown(ctx context.Context, httpServer *http.Server, draining *atomic.Bool) error {
	draining.Store(true)
	return httpServer.Shutdown(ctx)
}

func retry(ctx context.Context, every time.Duration, fn func() error) error {
	var err error
	for {
		err = fn()
		if err == nil {
			return nil
		}
		timer := time.NewTimer(every)
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
	}
}

func newLogger(level string, w io.Writer) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl}))
}

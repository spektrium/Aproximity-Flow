package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/engine"
)

func updateCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var file, sum, target, publicKey, configPath, dataDir string
	var rollback, wait bool
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&file, "file", "", "")
	flags.StringVar(&sum, "sha256", "", "")
	flags.StringVar(&target, "target", "", "")
	flags.StringVar(&publicKey, "public-key", os.Getenv("AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE"), "")
	flags.StringVar(&configPath, "config", os.Getenv("AFLOW_RUNNER_CONFIG"), "")
	flags.StringVar(&dataDir, "data-dir", os.Getenv("AFLOW_RUNNER_DATA_DIR"), "")
	flags.BoolVar(&rollback, "rollback", false, "")
	flags.BoolVar(&wait, "wait", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "invalid update arguments")
		return 2
	}
	if target == "" {
		path, err := os.Executable()
		if err != nil {
			fmt.Fprintln(stderr, "could not locate the runner binary")
			return 1
		}
		target = path
	}
	if managedBinary(target) {
		fmt.Fprintln(stderr, "this binary is managed by the Debian package; use apt to upgrade or reinstall it")
		return 1
	}
	var cfg configFile
	if configPath == "" {
		configPath = discoverConfigPath()
	}
	if configPath != "" {
		var err error
		cfg, err = loadConfig(options{path: configPath, dataDir: dataDir})
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		dataDir = cfg.DataDir
	}
	if dataDir == "" {
		fmt.Fprintln(stderr, "update needs --data-dir or a runner configuration so an active job can be checked")
		return 1
	}
	if rollback {
		if err := waitUntilIdle(ctx, dataDir, wait); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := rollbackFile(target); err != nil {
			fmt.Fprintln(stderr, "rollback failed")
			return 1
		}
		fmt.Fprintln(stdout, "rolled back")
		return 0
	}
	var payload []byte
	var err error
	switch {
	case file == "" && cfg.Server != "":
		payload, sum, err = downloadRelease(ctx, cfg, publicKey, stderr)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case file == "" || sum == "":
		fmt.Fprintln(stderr, "update needs --file and --sha256, or --config and a signing public key")
		return 2
	default:
		payload, err = os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(stderr, "could not read the release file")
			return 1
		}
	}
	if err := installPayload(ctx, target, dataDir, payload, sum, wait); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	fmt.Fprintln(stdout, "updated")
	return 0
}

func installPayload(ctx context.Context, target, dataDir string, payload []byte, sum string, wait bool) error {
	if distribution.Sum(payload, strings.ToLower(strings.TrimSpace(sum))) != nil {
		return errors.New("checksum mismatch")
	}
	if err := waitUntilIdle(ctx, dataDir, wait); err != nil {
		return err
	}
	// Recheck immediately before replacement so a job claimed after the idle
	// check is not interrupted by swapping the binary.
	if err := waitUntilIdle(ctx, dataDir, false); err != nil {
		return err
	}
	if err := replaceFile(target, payload); err != nil {
		return fmt.Errorf("could not replace the runner binary: %w", err)
	}
	return nil
}

func managedBinary(target string) bool {
	clean := filepath.Clean(target)
	if clean == "/usr/bin/aproximity-runner" {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved == "/usr/bin/aproximity-runner" {
		return true
	}
	return false
}

func waitUntilIdle(ctx context.Context, dataDir string, wait bool) error {
	if dataDir == "" {
		return errors.New("update needs a data directory to check for an active job")
	}
	if runnerProcessAlive(dataDir) && !drainRequested(dataDir) {
		return errors.New("runner process is running; drain it and wait until it is idle before replacing the binary")
	}
	deadline, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	for {
		if runnerProcessAlive(dataDir) && !drainRequested(dataDir) {
			return errors.New("runner process is running; drain it and wait until it is idle before replacing the binary")
		}
		busy, err := runnerBusy(dataDir)
		if err != nil {
			return err
		}
		if !busy {
			if runnerProcessAlive(dataDir) && !drainRequested(dataDir) {
				return errors.New("runner process is running; drain it and wait until it is idle before replacing the binary")
			}
			busy, err = runnerBusy(dataDir)
			if err != nil {
				return err
			}
			if busy {
				continue
			}
			return ctx.Err()
		}
		if !wait {
			return errors.New("runner has an active job; wait for its result to be acknowledged")
		}
		if err := waitContext(deadline, 200*time.Millisecond); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("active job was not acknowledged before the update deadline")
		}
	}
}

func replaceFile(target string, payload []byte) error {
	current, err := os.ReadFile(target)
	if err == nil {
		if err := writeAtomic(target+".previous", current, 0o755); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeAtomic(target, payload, 0o755)
}

func rollbackFile(target string) error {
	previous := target + ".previous"
	if _, err := os.Stat(previous); err != nil {
		return err
	}
	return os.Rename(previous, target)
}

func runnerBusy(dataDir string) (bool, error) {
	rec, err := loadExecution(filepath.Join(dataDir, "execution.json"))
	if err != nil {
		return false, err
	}
	return rec != nil && rec.Attempt != uuid.Nil && !rec.Acknowledged, nil
}

func downloadRelease(ctx context.Context, cfg configFile, publicKey string, stderr io.Writer) ([]byte, string, error) {
	if publicKey == "" {
		return nil, "", errors.New("refusing an unsigned download; set --public-key")
	}
	raw, err := os.ReadFile(publicKey)
	if err != nil {
		return nil, "", errors.New("could not read the signing public key")
	}
	pub, err := distribution.ParsePublicKey(raw)
	if err != nil {
		return nil, "", errors.New("signing public key is not ed25519")
	}
	p, err := newProtocol(cfg)
	if err != nil {
		return nil, "", err
	}
	defer p.http.CloseIdleConnections()
	var view distribution.View
	requestCtx, stop := context.WithTimeout(ctx, 20*time.Second)
	err = p.call(requestCtx, "distribution", nil, map[string]any{}, true, cfg.RunnerID, &view)
	stop()
	if err != nil {
		return nil, "", fmt.Errorf("distribution: %s", diagnostic(err))
	}
	if !view.Available || view.Manifest == nil {
		detail := view.Detail
		if detail == "" {
			detail = "distribution_unavailable"
		}
		return nil, "", errors.New(detail)
	}
	if err := distribution.Verify(pub, *view.Manifest); err != nil {
		return nil, "", errors.New("release manifest signature was rejected")
	}
	if view.Manifest.ProtocolVersion != engine.CurrentProtocolVersion {
		return nil, "", errors.New("runner protocol is not compatible with this release")
	}
	artifact, err := view.Manifest.Binary("linux", runtimeArch())
	if err != nil {
		return nil, "", errors.New("this operating system has no signed runner binary")
	}
	payload, err := downloadArtifact(ctx, p, artifact.SHA256)
	if err != nil {
		return nil, "", err
	}
	fmt.Fprintln(stderr, "verified signed release "+view.Manifest.Version)
	return payload, artifact.SHA256, nil
}

func downloadArtifact(ctx context.Context, p *protocol, sha string) ([]byte, error) {
	endpoint := *p.server
	endpoint.Path = "/runner/v1/distribution/artifact"
	endpoint.RawQuery = "os=linux&arch=" + runtimeArch()
	requestCtx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, errors.New("could not build the download request")
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	client := *p.http
	client.Timeout = 10 * time.Minute
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("could not download the runner binary")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("runner download was rejected")
	}
	payload, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	if err != nil {
		return nil, errors.New("could not read the runner binary")
	}
	sum := sha256.Sum256(payload)
	if hex.EncodeToString(sum[:]) != strings.ToLower(sha) {
		return nil, errors.New("checksum mismatch")
	}
	return payload, nil
}

func runtimeArch() string {
	switch runtime.GOARCH {
	case "amd64", "arm64":
		return runtime.GOARCH
	default:
		return runtime.GOARCH
	}
}

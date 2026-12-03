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

	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/engine"
)

func updateCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var file, sum, target, publicKey, configPath string
	var rollback, wait bool
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&file, "file", "", "")
	flags.StringVar(&sum, "sha256", "", "")
	flags.StringVar(&target, "target", "", "")
	flags.StringVar(&publicKey, "public-key", os.Getenv("AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE"), "")
	flags.StringVar(&configPath, "config", os.Getenv("AFLOW_RUNNER_CONFIG"), "")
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
	if rollback {
		if err := rollbackFile(target); err != nil {
			fmt.Fprintln(stderr, "rollback failed")
			return 1
		}
		fmt.Fprintln(stdout, "rolled back")
		return 0
	}
	dataDir := ""
	if configPath != "" {
		opts := options{path: configPath}
		cfg, err := loadConfig(opts)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1
		}
		dataDir = cfg.DataDir
		if file == "" {
			payload, digest, err := downloadRelease(ctx, cfg, publicKey, stderr)
			if err != nil {
				fmt.Fprintln(stderr, err.Error())
				return 1
			}
			file = ""
			sum = digest
			if err := installPayload(target, dataDir, payload, sum, wait, stderr); err != nil {
				fmt.Fprintln(stderr, err.Error())
				return 1
			}
			fmt.Fprintln(stdout, "updated")
			return 0
		}
	}
	if file == "" || sum == "" {
		fmt.Fprintln(stderr, "update needs --file and --sha256, or --config and a signing public key")
		return 2
	}
	payload, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintln(stderr, "could not read the release file")
		return 1
	}
	if err := installPayload(target, dataDir, payload, sum, wait, stderr); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	fmt.Fprintln(stdout, "updated")
	return 0
}

func installPayload(target, dataDir string, payload []byte, sum string, wait bool, stderr io.Writer) error {
	if distribution.Sum(payload, strings.ToLower(strings.TrimSpace(sum))) != nil {
		return errors.New("checksum mismatch")
	}
	if dataDir != "" {
		busy, err := runnerBusy(dataDir)
		if err != nil {
			return err
		}
		if busy && !wait {
			return errors.New("runner has an active job; rerun with --wait after it drains")
		}
		if busy && wait {
			deadline := time.Now().Add(2 * time.Minute)
			for time.Now().Before(deadline) {
				still, err := runnerBusy(dataDir)
				if err != nil {
					return err
				}
				if !still {
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
			if still, _ := runnerBusy(dataDir); still {
				return errors.New("active job did not finish before the update deadline")
			}
		}
	}
	if err := replaceFile(target, payload); err != nil {
		if restoreErr := rollbackFile(target); restoreErr != nil {
			fmt.Fprintln(stderr, "update failed and rollback failed")
		}
		return errors.New("could not replace the runner binary")
	}
	return nil
}

func replaceFile(target string, payload []byte) error {
	previous := target + ".previous"
	if _, err := os.Stat(target); err == nil {
		if err := copyFile(target, previous); err != nil {
			return err
		}
	}
	temp := target + ".new"
	if err := os.WriteFile(temp, payload, 0o755); err != nil {
		return err
	}
	if err := os.Rename(temp, target); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func rollbackFile(target string) error {
	previous := target + ".previous"
	if _, err := os.Stat(previous); err != nil {
		return err
	}
	return os.Rename(previous, target)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func runnerBusy(dataDir string) (bool, error) {
	rec, err := loadExecution(filepath.Join(dataDir, "execution.json"))
	if err != nil {
		return false, err
	}
	return rec != nil && rec.Attempt.String() != "00000000-0000-0000-0000-000000000000" && rec.Result == "", nil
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

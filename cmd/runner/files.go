package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/runnerauth"
)

const streamLimit = 128 << 20

func artifactRejected(err error) bool {
	var response *responseError
	return errors.As(err, &response) && (response.status == http.StatusBadRequest ||
		response.status == http.StatusRequestEntityTooLarge || response.status == http.StatusConflict && response.code == "conflict")
}

func (p *protocol) downloadArtifactTo(ctx context.Context, attempt uuid.UUID, epoch int64, file engine.GrantFile, dst io.Writer) (int64, error) {
	requestCtx, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	endpoint := *p.server
	endpoint.Path = "/runner/v1/artifacts/" + file.ID.String()
	if file.Private {
		endpoint.Path = "/runner/v1/private-data/" + file.ID.String()
	}
	if file.ProjectStorage {
		endpoint.Path = "/runner/v1/project-storage/" + file.ID.String()
	}
	query := url.Values{}
	query.Set("attempt_id", attempt.String())
	if file.ProjectStorage {
		query.Set("path", file.Path)
	}
	query.Set("fencing_epoch", strconv.FormatInt(epoch, 10))
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return 0, errors.New("could not build artifact request")
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	if p.session != uuid.Nil {
		req.Header.Set(runnerauth.SessionHeader, p.session.String())
	}
	result, err := p.artifactRequest(req)
	if err != nil {
		return 0, err
	}
	defer result.Body.Close()
	if result.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(io.LimitReader(result.Body, 64<<10))
		return 0, protocolError(result, payload)
	}
	if result.Header.Get("X-Checksum-SHA256") != file.SHA256 {
		return 0, errors.New("artifact checksum header does not match")
	}
	digest := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, digest), io.LimitReader(result.Body, streamLimit+1))
	if err != nil {
		return 0, err
	}
	if n == 0 || n > streamLimit || hex.EncodeToString(digest.Sum(nil)) != file.SHA256 {
		return 0, errors.New("artifact checksum does not match")
	}
	return n, nil
}

type uploadDestination struct {
	privateName, planEvidence string
	project                   bool
}

func (p *protocol) uploadArtifact(ctx context.Context, attempt uuid.UUID, epoch int64, path, sum string, body io.Reader, size int64, target uploadDestination) error {
	requestCtx, stop := context.WithTimeout(ctx, 5*time.Minute)
	defer stop()
	endpoint := *p.server
	endpoint.Path = "/runner/v1/artifacts"
	if target.privateName != "" {
		endpoint.Path = "/runner/v1/private-data"
	}
	if target.project {
		endpoint.Path = "/runner/v1/project-storage"
	}
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint.String(), body)
	if err != nil {
		return errors.New("could not build artifact request")
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Attempt-Id", attempt.String())
	req.Header.Set("X-Fencing-Epoch", strconv.FormatInt(epoch, 10))
	req.Header.Set("X-Artifact-Path", path)
	if target.privateName != "" {
		req.Header.Set("X-Private-Name", target.privateName)
		if target.planEvidence != "" {
			req.Header.Set("X-Flow-Plan-Report", target.planEvidence)
		}
	}
	req.Header.Set("X-Checksum-SHA256", sum)
	req.Header.Set("Authorization", "Bearer "+p.token)
	if p.session != uuid.Nil {
		req.Header.Set(runnerauth.SessionHeader, p.session.String())
	}
	result, err := p.artifactRequest(req)
	if err != nil {
		return err
	}
	defer result.Body.Close()
	if result.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(io.LimitReader(result.Body, 64<<10))
		return protocolError(result, payload)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(result.Body, 64<<10))
	return nil
}

func (p *protocol) artifactRequest(req *http.Request) (*http.Response, error) {
	// Large artifacts have a per-request deadline and share the TLS transport.
	client := *p.http
	client.Timeout = 0
	return client.Do(req)
}

func fileSHA(file io.ReadSeeker) (string, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func artifactDone(done []string, path string) bool {
	for _, item := range done {
		if item == path {
			return true
		}
	}
	return false
}

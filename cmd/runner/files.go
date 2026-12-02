package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/runnerauth"
)

const artifactLimit = 8 << 20

func (p *protocol) downloadArtifact(ctx context.Context, attempt uuid.UUID, epoch int64, fileID uuid.UUID, sum string) ([]byte, error) {
	requestCtx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	endpoint := *p.server
	endpoint.Path = "/runner/v1/artifacts/" + fileID.String()
	query := url.Values{}
	query.Set("attempt_id", attempt.String())
	query.Set("fencing_epoch", strconv.FormatInt(epoch, 10))
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, errors.New("could not build artifact request")
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	if p.session != uuid.Nil {
		req.Header.Set(runnerauth.SessionHeader, p.session.String())
	}
	result, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer result.Body.Close()
	body, err := io.ReadAll(io.LimitReader(result.Body, artifactLimit+1))
	if err != nil {
		return nil, err
	}
	if result.StatusCode != http.StatusOK || len(body) == 0 || len(body) > artifactLimit {
		return nil, errors.New("artifact download was rejected")
	}
	digest := sha256.Sum256(body)
	if hex.EncodeToString(digest[:]) != sum || result.Header.Get("X-Checksum-SHA256") != sum {
		return nil, errors.New("artifact checksum does not match")
	}
	return body, nil
}

func (p *protocol) uploadArtifact(ctx context.Context, attempt uuid.UUID, epoch int64, path string, body []byte) error {
	requestCtx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	sum := sha256.Sum256(body)
	return p.call(requestCtx, "artifacts", nil, map[string]any{
		"attempt_id":    attempt,
		"fencing_epoch": epoch,
		"path":          path,
		"sha256":        hex.EncodeToString(sum[:]),
		"data":          base64.StdEncoding.EncodeToString(body),
	}, true, uuid.Nil, nil)
}

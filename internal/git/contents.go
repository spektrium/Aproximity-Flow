package git

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// PipelineFile is the YAML of one discovered path at one commit.
type PipelineFile struct {
	Path   string
	Source string
}

// ListPipelineFiles reads the pipeline documents at sha. A missing path is
// omitted. The commit SHA is the caller's, not a branch name.
func (s *Store) ListPipelineFiles(ctx context.Context, projectID uuid.UUID, sha string) ([]PipelineFile, error) {
	if !exactSHA(sha) {
		return nil, ErrInvalid
	}
	remote, owner, name, _, token, err := s.projectRemote(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var out []PipelineFile
	for _, filePath := range []string{".flow.yaml", ".flow/pipeline.yaml"} {
		file, found, err := readPipelineFile(ctx, remote, token, owner, name, sha, filePath)
		if err != nil {
			return nil, err
		}
		if found {
			out = append(out, file)
		}
	}
	names, err := listPipelineDir(ctx, remote, token, owner, name, sha)
	if err != nil {
		return nil, err
	}
	for _, filePath := range names {
		file, found, err := readPipelineFile(ctx, remote, token, owner, name, sha, filePath)
		if err != nil {
			return nil, err
		}
		if found {
			out = append(out, file)
		}
	}
	return out, nil
}

// ReadPipelineFile reads one document at sha.
func (s *Store) ReadPipelineFile(ctx context.Context, projectID uuid.UUID, sha, filePath string) (string, error) {
	if !exactSHA(sha) {
		return "", ErrInvalid
	}
	remote, owner, name, _, token, err := s.projectRemote(ctx, projectID)
	if err != nil {
		return "", err
	}
	file, found, err := readPipelineFile(ctx, remote, token, owner, name, sha, filePath)
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNotFound
	}
	return file.Source, nil
}

func readPipelineFile(ctx context.Context, remote projectRemote, token, owner, name, sha, filePath string) (PipelineFile, bool, error) {
	payload, status, err := getContent(ctx, remote, token, owner, name, sha, filePath)
	if err != nil || status == http.StatusNotFound {
		return PipelineFile{}, false, err
	}
	var body struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	if json.Unmarshal(payload, &body) != nil || body.Type == "dir" || body.Content == "" {
		return PipelineFile{}, false, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' {
			return -1
		}
		return r
	}, body.Content))
	if err != nil || len(raw) == 0 || len(raw) > 256*1024 {
		return PipelineFile{}, false, ErrInvalid
	}
	return PipelineFile{Path: filePath, Source: string(raw)}, true, nil
}

func listPipelineDir(ctx context.Context, remote projectRemote, token, owner, name, sha string) ([]string, error) {
	payload, status, err := getContent(ctx, remote, token, owner, name, sha, ".flow/pipelines")
	if err != nil || status == http.StatusNotFound {
		return nil, err
	}
	var entries []struct {
		Type string `json:"type"`
		Name string `json:"name"`
		Path string `json:"path"`
	}
	if json.Unmarshal(payload, &entries) != nil {
		return nil, nil
	}
	out := []string{}
	for _, item := range entries {
		if item.Type != "file" || !strings.HasSuffix(item.Name, ".yaml") || strings.Contains(item.Name, "/") || strings.Contains(item.Name, "..") {
			continue
		}
		filePath := item.Path
		if filePath == "" {
			filePath = ".flow/pipelines/" + item.Name
		}
		out = append(out, filePath)
	}
	return out, nil
}

func getContent(ctx context.Context, remote projectRemote, token, owner, name, sha, filePath string) ([]byte, int, error) {
	owner, name = pathRef(owner), pathRef(name)
	leaf := pathRef(filePath)
	var path string
	if remote.provider == "github" {
		path = "/repos/" + owner + "/" + name + "/contents/" + leaf + "?ref=" + sha
	} else {
		path = "/api/v1/repos/" + owner + "/" + name + "/contents/" + leaf + "?ref=" + sha
	}
	payload, status, err := callRaw(ctx, remote.client, remote.base.String()+path, authHeader(remote.provider, token))
	if status == http.StatusNotFound {
		return nil, status, nil
	}
	return payload, status, err
}

func authHeader(provider, token string) string {
	if provider == "github" {
		return "Bearer " + token
	}
	return "token " + token
}

func callRaw(ctx context.Context, client *http.Client, rawURL, auth string) ([]byte, int, error) {
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, 0, ErrInvalid
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", auth)
		res, err := client.Do(req)
		if err != nil {
			return nil, 0, ErrInvalid
		}
		payload, readErr := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if readErr != nil {
			return nil, 0, ErrInvalid
		}
		if (res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable) && attempt == 0 {
			last = ErrInvalid
			continue
		}
		switch res.StatusCode {
		case http.StatusOK:
			return payload, res.StatusCode, nil
		case http.StatusNotFound:
			return nil, res.StatusCode, nil
		case http.StatusUnauthorized:
			return nil, res.StatusCode, ErrUnauthenticated
		case http.StatusForbidden:
			return nil, res.StatusCode, ErrForbidden
		default:
			return nil, res.StatusCode, ErrInvalid
		}
	}
	if last != nil {
		return nil, 0, last
	}
	return nil, 0, ErrInvalid
}

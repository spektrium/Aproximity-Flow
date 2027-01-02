package git

import (
	"bytes"
	"context"
	"crypto/sha1" // Git blob object IDs, never used to authenticate requests.
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
)

// Only a complete commit tree proves absence. A contents 404 is always
// inconclusive, including on private repositories that hide access errors.
var (
	ErrIncomplete = errors.New("incomplete Git discovery")
	ErrContent    = errors.New("invalid Git content")
)

type PipelineFile struct {
	Path   string
	Source string
}

func (s *Store) ListPipelineFiles(ctx context.Context, project uuid.UUID, sha string) ([]PipelineFile, error) {
	return s.pipelineFiles(ctx, project, sha, "")
}

func (s *Store) ReadPipelineFile(ctx context.Context, project uuid.UUID, sha, path string) (string, error) {
	if !compiler.ValidPipelinePath(path) {
		return "", ErrInvalid
	}
	files, err := s.pipelineFiles(ctx, project, sha, path)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", ErrNotFound
	}
	return files[0].Source, nil
}

func (s *Store) pipelineFiles(ctx context.Context, project uuid.UUID, sha, only string) ([]PipelineFile, error) {
	if !exactSHA(sha) {
		return nil, ErrInvalid
	}
	remote, owner, name, _, token, err := s.projectRemote(ctx, project)
	if err != nil {
		return nil, err
	}
	return discoverFiles(ctx, remote, token, owner, name, sha, only)
}

func discoverFiles(ctx context.Context, remote projectRemote, token, owner, name, sha, only string) ([]PipelineFile, error) {
	var commit struct {
		SHA  string `json:"sha"`
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
		Commit struct {
			Tree struct {
				SHA string `json:"sha"`
			} `json:"tree"`
		} `json:"commit"`
	}
	if err := readGitObject(ctx, remote, token, owner, name, "git/commits/"+sha, &commit, 1<<20); err != nil {
		return nil, err
	}
	root := commit.Tree.SHA
	if remote.provider != "github" {
		root = commit.Commit.Tree.SHA
	}
	if commit.SHA != sha || !exactSHA(root) {
		return nil, ErrIncomplete
	}
	tree, err := readCommitTree(remote.provider, func(query string, page *treePage) error {
		if err := readGitObject(ctx, remote, token, owner, name, "git/trees/"+root+query, page, 8<<20); err != nil {
			return err
		}
		if page.SHA != root || page.Entries == nil {
			return ErrIncomplete
		}
		return nil
	})
	if errors.Is(err, ErrInvalid) {
		return nil, ErrIncomplete
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for path, entry := range tree {
		if path == ".flow" || path == ".flow/pipelines" {
			if entry.Type != "tree" {
				return nil, ErrContent
			}
			continue
		}
		if !compiler.ValidPipelinePath(path) {
			continue
		}
		if entry.Type != "blob" || (entry.Mode != "100644" && entry.Mode != "100755") {
			return nil, ErrContent
		}
		if only == "" || path == only {
			names = append(names, path)
		}
	}
	if len(names) > 64 {
		return nil, ErrIncomplete
	}
	sort.Strings(names)
	files := make([]PipelineFile, 0, len(names))
	total := 0
	for _, path := range names {
		file, err := readPipelineFile(ctx, remote, token, owner, name, sha, path, tree[path].SHA)
		if err != nil {
			return nil, err
		}
		// Also check bytes. A proxy or a provider returning a different revision
		// must not substitute its YAML for the blob named in this tree.
		blob := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(file.Source), file.Source)))
		if fmt.Sprintf("%x", blob) != tree[path].SHA {
			return nil, ErrIncomplete
		}
		total += len(file.Source)
		if total > 4<<20 {
			return nil, ErrIncomplete
		}
		files = append(files, file)
	}
	return files, nil
}

func readPipelineFile(ctx context.Context, remote projectRemote, token, owner, name, sha, path, expected string) (PipelineFile, error) {
	var body struct {
		Type     string  `json:"type"`
		Path     string  `json:"path"`
		Encoding string  `json:"encoding"`
		Content  *string `json:"content"`
		Size     *int    `json:"size"`
		SHA      string  `json:"sha"`
	}
	err := readGitObject(ctx, remote, token, owner, name, "contents/"+pathRef(path)+"?ref="+sha, &body, 1<<20)
	if err != nil {
		return PipelineFile{}, err
	}
	if body.Type != "file" || body.Path != path || body.Encoding != "base64" || body.Content == nil || body.Size == nil || body.SHA != expected {
		return PipelineFile{}, ErrContent
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(*body.Content)
	if err != nil || len(raw) != *body.Size || len(raw) > compiler.MaxSource || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return PipelineFile{}, ErrContent
	}
	return PipelineFile{Path: path, Source: string(raw)}, nil
}

func readGitObject(ctx context.Context, remote projectRemote, token, owner, name, path string, target any, limit int64) error {
	prefix, auth := "/api/v1/repos/", "token "
	if remote.provider == "github" {
		prefix, auth = "/repos/", "Bearer "
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remote.base.String()+prefix+pathRef(owner)+"/"+pathRef(name)+"/"+path, nil)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", auth+token)
	res, err := remote.client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrUnauthenticated
	case http.StatusForbidden:
		if res.Header.Get("Retry-After") != "" || res.Header.Get("X-RateLimit-Remaining") == "0" {
			return ErrUnavailable
		}
		return ErrForbidden
	case http.StatusNotFound:
		return ErrIncomplete
	default:
		return ErrUnavailable
	}
	payload, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return ErrUnavailable
	}
	if int64(len(payload)) > limit || strings.Contains(res.Header.Get("Link"), `rel="next"`) && !strings.Contains(path, "/trees/") {
		return ErrIncomplete
	}
	if !utf8.Valid(payload) || json.Unmarshal(payload, target) != nil {
		return ErrContent
	}
	return nil
}

//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGitTalksToLocalGiteaAndForgejo(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal(err)
	}
	t.Run("gitea", func(t *testing.T) { talk(t, "gitea/gitea:1.22", "gitea") })
	t.Run("forgejo", func(t *testing.T) { talk(t, "codeberg.org/forgejo/forgejo:7", "forgejo") })
}

func talk(t *testing.T, image, provider string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "run", "-d", "--label", "aflow.test=git-provider",
		"-p", "127.0.0.1::3000",
		"-e", "GITEA__security__INSTALL_LOCK=true",
		"-e", "GITEA__database__DB_TYPE=sqlite3",
		"-e", "GITEA__server__DOMAIN=127.0.0.1",
		"-e", "GITEA__server__HTTP_PORT=3000",
		"-e", "GITEA__server__DISABLE_SSH=true",
		"-e", "GITEA__webhook__ALLOWED_HOST_LIST=loopback",
		image)
	// docker run can pull the image on a cold CI runner. Its progress goes
	// to stderr; only stdout contains the container identifier.
	var startup bytes.Buffer
	cmd.Stderr = &startup
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("start %s: %v %s", provider, err, startup.String())
	}
	name := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", name).Run() })
	// The port can be absent while the daemon populates the container's
	// network state, even after docker run -d returned the container ID.
	deadline := time.Now().Add(10 * time.Second)
	var published []byte
	for {
		published, err = exec.Command("docker", "port", name, "3000/tcp").CombinedOutput()
		if err == nil && strings.HasPrefix(strings.TrimSpace(string(published)), "127.0.0.1:") {
			break
		}
		if time.Now().After(deadline) {
			logs, _ := exec.Command("docker", "logs", "--tail", "20", name).CombinedOutput()
			t.Fatalf("published port for %s: %v %s\n%s", provider, err, published, logs)
		}
		time.Sleep(200 * time.Millisecond)
	}
	base := "http://" + strings.TrimSpace(string(published))
	waitReady(t, base+"/api/v1/version")
	admin := exec.Command("docker", "exec", "-u", "git", name, provider, "admin", "user", "create", "--admin", "--username", "flow", "--password", "correcthorsebattery", "--email", "flow@example.com", "--must-change-password=false")
	if out, err = admin.CombinedOutput(); err != nil {
		t.Fatalf("user %s: %v %s", provider, err, out)
	}
	token := accessToken(t, base)
	private := provider == "forgejo"
	repo := createRepo(t, base, token, private)
	if repo.Name != "flow" || repo.ID == 0 || repo.Private != private {
		t.Fatalf("%s repo %+v", provider, repo)
	}
	file := putReadme(t, base, token)
	if len(file) != 40 {
		t.Fatalf("%s sha %s", provider, file)
	}
	var tree struct {
		Total     int   `json:"total_count"`
		Truncated *bool `json:"truncated"`
		Entries   []struct {
			Path string `json:"path"`
		} `json:"tree"`
	}
	callProvider(t, http.MethodGet, base+"/api/v1/repos/flow/flow/git/trees/"+file+"?recursive=true&per_page=100&page=1", token, "", &tree)
	if tree.Total != 1 || tree.Truncated == nil || *tree.Truncated || len(tree.Entries) != 1 || tree.Entries[0].Path != "README.md" {
		t.Fatalf("%s tree by exact commit SHA: %+v", provider, tree)
	}
	if private {
		checkoutPrivateCommit(t, ctx, base, token, file)
	}
	status := postProviderStatus(t, base, token, file)
	if status != "pending" {
		t.Fatalf("%s status %s", provider, status)
	}
	listed := listProviderRepos(t, base, token)
	if len(listed) != 1 || listed[0].Name != "flow" || listed[0].ID != repo.ID {
		t.Fatalf("%s list %+v", provider, listed)
	}
	checkLocalReturn(t, provider, base, token, file, repo.ID)
}

func waitReady(t *testing.T, raw string) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		res, err := http.Get(raw)
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
			last = fmt.Errorf("status %d", res.StatusCode)
		} else {
			last = err
		}
		time.Sleep(time.Second)
	}
	t.Fatal(last)
}

func accessToken(t *testing.T, base string) string {
	t.Helper()
	body := bytes.NewBufferString(`{"name":"ci","scopes":["all"]}`)
	req, err := http.NewRequest(http.MethodPost, base+"/api/v1/users/flow/tokens", body)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth("flow", "correcthorsebattery")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("token status %d", res.StatusCode)
	}
	var parsed struct {
		SHA1 string `json:"sha1"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || parsed.SHA1 == "" {
		t.Fatal("provider returned no usable token")
	}
	return parsed.SHA1
}

type providerRepo struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Private bool   `json:"private"`
}

func createRepo(t *testing.T, base, token string, private bool) providerRepo {
	t.Helper()
	var repo providerRepo
	callProvider(t, http.MethodPost, base+"/api/v1/user/repos", token, fmt.Sprintf(`{"name":"flow","auto_init":false,"private":%t}`, private), &repo)
	return repo
}

func putReadme(t *testing.T, base, token string) string {
	t.Helper()
	var created struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	callProvider(t, http.MethodPost, base+"/api/v1/repos/flow/flow/contents/README.md", token, `{"content":"aGVsbG8=","message":"init"}`, &created)
	return created.Commit.SHA
}

func postProviderStatus(t *testing.T, base, token, sha string) string {
	t.Helper()
	body := `{"context":"aproximity/pipeline","description":"pipeline queued","state":"pending"}`
	callProvider(t, http.MethodPost, base+"/api/v1/repos/flow/flow/statuses/"+sha, token, body, nil)
	var rows []struct {
		State   string `json:"state"`
		Status  string `json:"status"`
		Context string `json:"context"`
	}
	raw := callProvider(t, http.MethodGet, base+"/api/v1/repos/flow/flow/statuses/"+sha, token, "", &rows)
	for _, row := range rows {
		state := row.State
		if state == "" {
			state = row.Status
		}
		if row.Context == "aproximity/pipeline" && state != "" {
			return state
		}
	}
	t.Fatalf("statuses %s", raw)
	return ""
}

func listProviderRepos(t *testing.T, base, token string) []providerRepo {
	t.Helper()
	var repos []providerRepo
	callProvider(t, http.MethodGet, base+"/api/v1/user/repos", token, "", &repos)
	return repos
}

func callProvider(t *testing.T, method, raw, token, body string, dest any) []byte {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, raw, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		t.Fatalf("%s %s %d %s", method, raw, res.StatusCode, payload)
	}
	if dest != nil {
		if err := json.Unmarshal(payload, dest); err != nil {
			t.Fatalf("decode %s", payload)
		}
	}
	return payload
}

// Use only the disposable loopback account. No user Git credentials, helpers
// or remote URLs containing a token should enter the checkout.
func checkoutPrivateCommit(t *testing.T, ctx context.Context, base, token, sha string) {
	t.Helper()
	home := t.TempDir()
	url := base + "/flow/flow.git"
	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "PATH=" + os.Getenv("PATH")}
		return cmd.Run()
	}
	if err := run("ls-remote", url); err == nil {
		t.Fatal("private repository was readable anonymously")
	}
	if err := os.WriteFile(filepath.Join(home, ".netrc"), []byte("machine 127.0.0.1 login flow password "+token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run("clone", "--no-checkout", url, "clone"); err != nil {
		t.Fatalf("private clone: %v", err)
	}
	if err := run("-C", "clone", "checkout", "--detach", sha); err != nil {
		t.Fatalf("checkout exact commit: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(home, "clone", "README.md")); err != nil || string(data) != "hello" {
		t.Fatal("unexpected checkout content")
	}
}

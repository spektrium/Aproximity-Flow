//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/server"
)

func TestLogsAreChunkedScopedAndReplayable(t *testing.T) {
	dsn := disposableDatabase(t)
	ctx := context.Background()
	files, err := db.MigrationFS("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Up(ctx, dsn, files); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accounts, err := identity.NewService(pool, "local-bootstrap-token-1", time.Hour, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue := &engine.Store{Pool: pool, Accounts: accounts}
	spool := &logs.Store{Pool: pool, Accounts: accounts}
	handler := server.NewHandler(server.Options{
		Config:   config.Config{Environment: config.EnvDevelopment, ReadyTimeout: time.Second},
		Logger:   log,
		Store:    health.NewPGStore(pool),
		Identity: &identity.Handler{Service: accounts, Log: log},
		Compiler: &compiler.Handler{Store: &compiler.Store{Pool: pool, Accounts: accounts}, Log: log},
		Engine:   &engine.Handler{Store: queue, Log: log},
		Logs:     &logs.Handler{Store: spool, Log: log},
	})
	csrf, csrfCookie := csrfToken(t, handler)
	session := bootstrapAdmin(t, handler, csrf, csrfCookie)
	actor := userFrom(t, handler, session)
	org := decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations", map[string]string{"name": "Platform"}, []http.Cookie{session, csrfCookie}, csrf))
	project := mustParse(t, decodeID(t, call(t, handler, http.MethodPost, "/api/v1/organizations/"+org+"/projects", map[string]string{"name": "flow"}, []http.Cookie{session, csrfCookie}, csrf)))
	source := "version: 1\nstages: [build]\ndefaults:\n  image: alpine:3.22\njobs:\n  compile:\n    stage: build\n    steps: [{run: echo hi}]\n"
	if saved := call(t, handler, http.MethodPost, "/api/v1/projects/"+project.String()+"/pipeline", map[string]string{"source": source}, []http.Cookie{session, csrfCookie}, csrf); saved.Code != http.StatusCreated {
		t.Fatalf("snapshot %d", saved.Code)
	}
	if _, _, err := queue.CreateRun(ctx, actor, project, "", "test", engine.RunMeta{}); err != nil {
		t.Fatal(err)
	}
	runner, enrollment, _, err := queue.CreateEnrollment(ctx, actor, mustParse(t, org), "slot", nil, 1, false, "test")
	if err != nil {
		t.Fatal(err)
	}
	_ = runner
	credential, _, err := queue.Enroll(ctx, enrollment, "dev", 1)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := queue.Acquire(ctx, credential)
	if err != nil || grant == nil {
		t.Fatal(err)
	}
	if err := queue.Start(ctx, credential, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	xss := []byte("<script>alert(1)</script>\n")
	acked, err := spool.Append(ctx, credential, grant.AttemptID, grant.FencingEpoch, 1, xss)
	if err != nil || acked != 1 {
		t.Fatalf("append %d %v", acked, err)
	}
	again, err := spool.Append(ctx, credential, grant.AttemptID, grant.FencingEpoch, 1, xss)
	if err != nil || again != 1 {
		t.Fatalf("duplicate %d %v", again, err)
	}
	if _, err := spool.Append(ctx, credential, grant.AttemptID, grant.FencingEpoch, 1, []byte("other")); err != logs.ErrConflict {
		t.Fatalf("conflict %v", err)
	}
	if _, err := spool.Append(ctx, credential, grant.AttemptID, grant.FencingEpoch, 3, []byte("after-gap\n")); err != nil {
		t.Fatal(err)
	}
	page, err := spool.Read(ctx, actor, grant.AttemptID, 0, 0)
	if err != nil || len(page.Chunks) != 2 || len(page.Gaps) != 1 || page.Gaps[0].Before != 3 {
		t.Fatalf("page %+v %v", page, err)
	}
	if !strings.Contains(page.Chunks[0].Text, "<script>") {
		t.Fatal("payload was rewritten")
	}
	replay, err := spool.Read(ctx, actor, grant.AttemptID, 1, 0)
	if err != nil || len(replay.Chunks) != 1 || replay.Chunks[0].Sequence != 3 || strings.Contains(replay.Chunks[0].Text, "<script>") {
		t.Fatalf("replay %+v %v", replay, err)
	}
	started := time.Now()
	var total int
	for i := int64(4); i <= 103; i++ {
		payload := bytes.Repeat([]byte("x"), 32*1024)
		if _, err := spool.Append(ctx, credential, grant.AttemptID, grant.FencingEpoch, i, payload); err != nil {
			t.Fatal(err)
		}
		total += len(payload)
	}
	cursor := int64(3)
	got := 0
	for {
		part, err := spool.Read(ctx, actor, grant.AttemptID, cursor, logs.PageSize)
		if err != nil {
			t.Fatal(err)
		}
		if len(part.Chunks) == 0 {
			break
		}
		for _, chunk := range part.Chunks {
			got += len(chunk.Text)
		}
		cursor = part.Next
	}
	if got != total {
		t.Fatalf("benchmark bytes %d want %d", got, total)
	}
	if time.Since(started) > 20*time.Second {
		t.Fatalf("large spool took %s", time.Since(started))
	}
	createdUser := call(t, handler, http.MethodPost, "/api/v1/users", map[string]string{
		"username": "hopper", "email": "hopper@example.com", "display_name": "Hopper", "platform_role": "member",
	}, []http.Cookie{session, csrfCookie}, csrf)
	var member struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	if createdUser.Code != http.StatusCreated || json.Unmarshal(createdUser.Body.Bytes(), &member) != nil || member.TemporaryPassword == "" {
		t.Fatalf("user %d %s", createdUser.Code, createdUser.Body.String())
	}
	hopper := call(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "hopper", "password": member.TemporaryPassword}, []http.Cookie{csrfCookie}, csrf)
	hidden := call(t, handler, http.MethodGet, "/api/v1/attempts/"+grant.AttemptID.String()+"/logs", nil, []http.Cookie{cookieNamed(t, hopper, "aflow_session")})
	if hidden.Code != http.StatusNotFound {
		t.Fatalf("scope %d %s", hidden.Code, hidden.Body.String())
	}
}

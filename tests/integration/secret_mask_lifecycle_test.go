//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/runnerauth"
	"aproximity.dev/flow/internal/variables"
)

func TestExternalSecretMasksFollowTerminalCommit(t *testing.T) {
	lab := newBarrierLab(t)
	close(lab.release)
	lab.queue.AttemptClosed = lab.providers.ForgetAttempt
	ctx := runnerauth.WithSession(t.Context(), lab.session)
	grant := acquireBarrierGrant(t, lab)
	if err := lab.queue.Start(ctx, lab.token, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	spool := maskedSpool(lab)
	if _, err := spool.Append(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, 1, []byte("before "+barrierSecret+"\n")); err != nil {
		t.Fatal(err)
	}
	assertStoredLogHidden(t, lab, grant.AttemptID)

	if err := lab.queue.Cancel(t.Context(), lab.actor, lab.run.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if masks := lab.providers.AttemptMasks(grant.AttemptID); len(masks) == 0 {
		t.Fatal("cancel cleared masks before the running attempt finished")
	}
	if _, err := spool.Append(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, 2, []byte("last "+barrierSecret+"\n")); err != nil {
		t.Fatalf("last chunk during cancel: %v", err)
	}

	if _, err := lab.queue.Pool.Exec(t.Context(), `
		CREATE FUNCTION mask_lifecycle_fail() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'forced rollback'; END $$;
		CREATE TRIGGER mask_lifecycle_fail BEFORE INSERT ON event_outbox
		FOR EACH ROW EXECUTE FUNCTION mask_lifecycle_fail()`); err != nil {
		t.Fatal(err)
	}
	if err := lab.queue.Finish(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, "succeeded"); err == nil {
		t.Fatal("finish committed through a forced outbox failure")
	}
	if masks := lab.providers.AttemptMasks(grant.AttemptID); len(masks) == 0 {
		t.Fatal("rollback cleared masks while the attempt was still live")
	}
	var status string
	if err := lab.queue.Pool.QueryRow(t.Context(), `SELECT status FROM job_attempts WHERE id = $1`, grant.AttemptID).Scan(&status); err != nil || status != "running" {
		t.Fatalf("attempt after rollback: %s %v", status, err)
	}
	if _, err := lab.queue.Pool.Exec(t.Context(), `DROP TRIGGER mask_lifecycle_fail ON event_outbox; DROP FUNCTION mask_lifecycle_fail()`); err != nil {
		t.Fatal(err)
	}

	if err := lab.queue.Finish(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := lab.queue.Pool.QueryRow(t.Context(), `SELECT status FROM job_attempts WHERE id = $1`, grant.AttemptID).Scan(&status); err != nil || status != "canceled" {
		t.Fatalf("late success after cancel: %s %v", status, err)
	}
	if masks := lab.providers.AttemptMasks(grant.AttemptID); len(masks) != 0 {
		t.Fatalf("masks remained after commit: %#v", masks)
	}
	if _, err := spool.Append(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, 3, []byte("after "+barrierSecret+"\n")); err == nil {
		t.Fatal("a chunk was accepted after the attempt closed")
	}
	var leaked int
	if err := lab.queue.Pool.QueryRow(t.Context(), `SELECT count(*) FROM log_chunks WHERE attempt_id = $1 AND position($2 in convert_from(payload, 'UTF8')) > 0`, grant.AttemptID, barrierSecret).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("stored log contains the secret: %d %v", leaked, err)
	}
	page, err := spool.Read(t.Context(), lab.actor, grant.AttemptID, 0, 0)
	if err != nil || len(page.Chunks) != 2 {
		t.Fatalf("stored log after close: %+v %v", page, err)
	}
	for _, chunk := range page.Chunks {
		if strings.Contains(chunk.Text, barrierSecret) {
			t.Fatalf("read returned the secret: %q", chunk.Text)
		}
	}

	down := &variables.Store{Pool: lab.queue.Pool, Accounts: lab.queue.Accounts, Key: bytesRepeat(), External: maskErrorResolver{err: errors.New("mask lookup failed")}}
	if _, err := down.RedactStored(t.Context(), grant.AttemptID, []byte("already redacted")); err == nil {
		t.Fatal("stored read ignored a mask lookup failure")
	}
}

func TestExternalSecretMasksClearedAfterLostLease(t *testing.T) {
	lab := newBarrierLab(t)
	close(lab.release)
	lab.queue.AttemptClosed = lab.providers.ForgetAttempt
	ctx := runnerauth.WithSession(t.Context(), lab.session)
	grant := acquireBarrierGrant(t, lab)
	if err := lab.queue.Start(ctx, lab.token, grant.AttemptID, grant.FencingEpoch); err != nil {
		t.Fatal(err)
	}
	spool := maskedSpool(lab)
	if _, err := spool.Append(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, 1, []byte("live "+barrierSecret+"\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := lab.queue.Pool.Exec(t.Context(), `UPDATE leases SET expires_at = now() - interval '1 second' WHERE attempt_id = $1`, grant.AttemptID); err != nil {
		t.Fatal(err)
	}
	if masks := lab.providers.AttemptMasks(grant.AttemptID); len(masks) == 0 {
		t.Fatal("masks disappeared before the lost lease was committed")
	}
	lost, err := lab.queue.Recover(t.Context())
	if err != nil || lost != 1 {
		t.Fatalf("recover %d %v", lost, err)
	}
	if masks := lab.providers.AttemptMasks(grant.AttemptID); len(masks) != 0 {
		t.Fatalf("masks remained after the lost lease committed: %#v", masks)
	}
	if _, err := spool.Append(ctx, lab.token, grant.AttemptID, grant.FencingEpoch, 2, []byte("late "+barrierSecret+"\n")); err == nil {
		t.Fatal("a chunk was stored after the lease was lost")
	}
	assertStoredLogHidden(t, lab, grant.AttemptID)
	page, err := spool.Read(t.Context(), lab.actor, grant.AttemptID, 0, 0)
	if err != nil || len(page.Chunks) != 1 || strings.Contains(page.Chunks[0].Text, barrierSecret) {
		t.Fatalf("stored log after lease loss: %+v %v", page, err)
	}
}

func acquireBarrierGrant(t *testing.T, lab *barrierLab) engine.Grant {
	t.Helper()
	rec := lab.acquire(false, uuid.NewString())
	var grant engine.Grant
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &grant) != nil || grant.Secrets["USED"] != barrierSecret {
		t.Fatalf("acquire %d %s", rec.Code, rec.Body.String())
	}
	return grant
}

func maskedSpool(lab *barrierLab) *logs.Store {
	return &logs.Store{Pool: lab.queue.Pool, Accounts: lab.queue.Accounts, Redact: lab.variables.Redact, RedactStored: lab.variables.RedactStored}
}

func assertStoredLogHidden(t *testing.T, lab *barrierLab, attempt uuid.UUID) {
	t.Helper()
	var payload string
	if err := lab.queue.Pool.QueryRow(t.Context(), `SELECT convert_from(payload, 'UTF8') FROM log_chunks WHERE attempt_id = $1 AND sequence = 1`, attempt).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(payload, barrierSecret) || payload == "" {
		t.Fatalf("ingest stored an unmasked chunk: %q", payload)
	}
}

type maskErrorResolver struct{ err error }

func (r maskErrorResolver) ValidateBinding(context.Context, uuid.UUID, variables.ExternalBinding) error {
	return nil
}
func (r maskErrorResolver) ResolveBinding(context.Context, uuid.UUID, variables.ExternalBinding) (string, error) {
	return "", r.err
}
func (r maskErrorResolver) CheckDelivery(context.Context, uuid.UUID, string, string) error {
	return nil
}
func (r maskErrorResolver) RememberMasks(uuid.UUID, []string)         {}
func (r maskErrorResolver) AttemptMasks(uuid.UUID) []string           { return nil }
func (r maskErrorResolver) DeliveryMasks(context.Context, uuid.UUID) ([]string, error) {
	return nil, r.err
}

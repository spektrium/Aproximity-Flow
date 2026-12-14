package git

import (
	"context"
	"strings"
)

// tagPin is the commit a signed tag push is allowed to name.
// unresolved means the payload did not prove a commit and the provider lookup failed.
// raced means the signed head commit and the provider disagree; the provider commit is pinned
// and the run must not be treated as protected.
type tagPin struct {
	SHA        string
	Unresolved bool
	Raced      bool
}

// pinTagCommit dereferences an annotated tag when the provider returns the commit.
// A lightweight tag may name that commit in head_commit. after alone is not proof:
// on GitHub it can be the tag object. A failed lookup does not fall open.
func pinTagCommit(after, head, resolved string, headPresent bool) tagPin {
	after, head, resolved = strings.ToLower(after), strings.ToLower(head), strings.ToLower(resolved)
	if exactSHA(resolved) {
		if headPresent && exactSHA(head) && head != resolved {
			return tagPin{SHA: resolved, Raced: true}
		}
		return tagPin{SHA: resolved}
	}
	if headPresent && exactSHA(head) {
		return tagPin{SHA: head}
	}
	return tagPin{Unresolved: true}
}

func zeroSHA(value string) bool {
	return len(value) == 40 && strings.Trim(value, "0") == ""
}

func (s *Store) commitForTag(ctx context.Context, conn connection, owner, name, ref string) (string, error) {
	raw, err := s.token(ctx, conn.ID)
	if err != nil {
		return "", err
	}
	defer clear(raw)
	base, client, err := s.remote(ctx, conn)
	if err != nil {
		return "", err
	}
	return resolveTip(ctx, client, conn.Provider, base, string(raw), owner, name, ref)
}

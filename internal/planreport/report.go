// Package planreport keeps only reviewable metadata from a native plan.
package planreport

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
)

var (
	errInvalid = errors.New("invalid or unsupported infrastructure plan report")
	version    = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}([+-][A-Za-z0-9.-]{1,48})?$`)
)

type Report struct {
	Tool       string `json:"tool"`
	Version    string `json:"version"`
	PlanSHA256 string `json:"plan_sha256"`
	LockSHA256 string `json:"provider_lock_sha256,omitempty"`
	Create     int    `json:"create"`
	Update     int    `json:"update"`
	Delete     int    `json:"delete"`
	Replace    int    `json:"replace"`
}

func validDigest(value string) bool {
	_, err := hex.DecodeString(value)
	return len(value) == 64 && err == nil
}

func (r Report) Valid(sha string) bool {
	return (r.Tool == "tofu" || r.Tool == "terraform") && version.MatchString(r.Version) &&
		r.PlanSHA256 == sha && validDigest(sha) && (r.LockSHA256 == "" || validDigest(r.LockSHA256)) &&
		r.Create >= 0 && r.Update >= 0 && r.Delete >= 0 && r.Replace >= 0 &&
		r.Create <= 100000 && r.Update <= 100000 && r.Delete <= 100000 && r.Replace <= 100000
}

func Parse(tool, sha, lock string, raw []byte) (Report, error) {
	var shown struct {
		Version     string `json:"terraform_version"`
		TofuVersion string `json:"tofu_version"`
		Format      string `json:"format_version"`
		Resources   []struct {
			Change struct {
				Actions []string `json:"actions"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal(raw, &shown); err != nil || len(shown.Format) < 2 || shown.Format[:2] != "1." {
		return Report{}, errInvalid
	}
	out := Report{Tool: tool, Version: shown.Version, PlanSHA256: sha, LockSHA256: lock}
	if tool == "tofu" && shown.TofuVersion != "" {
		out.Version = shown.TofuVersion
	}
	for _, resource := range shown.Resources {
		a := resource.Change.Actions
		switch {
		case slices.Equal(a, []string{"create"}):
			out.Create++
		case slices.Equal(a, []string{"update"}):
			out.Update++
		case slices.Equal(a, []string{"delete"}):
			out.Delete++
		case slices.Equal(a, []string{"create", "delete"}), slices.Equal(a, []string{"delete", "create"}):
			out.Replace++
		case slices.Equal(a, []string{"read"}), slices.Equal(a, []string{"no-op"}):
		default:
			return Report{}, errInvalid
		}
	}
	if !out.Valid(sha) {
		return Report{}, errInvalid
	}
	return out, nil
}

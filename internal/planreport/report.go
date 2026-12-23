// Package planreport keeps only reviewable metadata from a native plan.
package planreport

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const maxResources = 200

var (
	errInvalid = errors.New("invalid or unsupported infrastructure plan report")
	version    = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}([+-][A-Za-z0-9.-]{1,48})?$`)
	resourceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]"-]{0,255}$`)
)

type Resource struct {
	Type    string `json:"type"`
	Address string `json:"address"`
	Action  string `json:"action"`
}

type Report struct {
	Tool       string     `json:"tool"`
	Version    string     `json:"version"`
	PlanSHA256 string     `json:"plan_sha256"`
	LockSHA256 string     `json:"provider_lock_sha256,omitempty"`
	Create     int        `json:"create"`
	Update     int        `json:"update"`
	Delete     int        `json:"delete"`
	Replace    int        `json:"replace"`
	Resources  []Resource `json:"resources,omitempty"`
	Truncated  bool       `json:"truncated,omitempty"`
}

func validDigest(value string) bool {
	_, err := hex.DecodeString(value)
	return len(value) == 64 && err == nil
}

func (r Report) Valid(sha string) bool {
	if !((r.Tool == "tofu" || r.Tool == "terraform") && version.MatchString(r.Version) &&
		r.PlanSHA256 == sha && validDigest(sha) && (r.LockSHA256 == "" || validDigest(r.LockSHA256)) &&
		r.Create >= 0 && r.Update >= 0 && r.Delete >= 0 && r.Replace >= 0 &&
		r.Create <= 100000 && r.Update <= 100000 && r.Delete <= 100000 && r.Replace <= 100000) {
		return false
	}
	if len(r.Resources) > maxResources {
		return false
	}
	for _, item := range r.Resources {
		if !safeResource(item) {
			return false
		}
	}
	return true
}

func safeResource(item Resource) bool {
	if item.Action != "create" && item.Action != "update" && item.Action != "delete" && item.Action != "replace" {
		return false
	}
	if item.Type == "" || item.Address == "" || len(item.Type) > 128 || len(item.Address) > 256 {
		return false
	}
	if !resourceID.MatchString(item.Type) {
		return false
	}
	for _, r := range item.Address {
		if r < 32 || r == 127 || unicode.IsControl(r) {
			return false
		}
	}
	return !strings.Contains(item.Address, "${")
}

func Parse(tool, sha, lock string, raw []byte) (Report, error) {
	var shown struct {
		Version     string `json:"terraform_version"`
		TofuVersion string `json:"tofu_version"`
		Format      string `json:"format_version"`
		Resources   []struct {
			Address string `json:"address"`
			Type    string `json:"type"`
			Change  struct {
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
		action := ""
		switch {
		case slices.Equal(a, []string{"create"}):
			out.Create++
			action = "create"
		case slices.Equal(a, []string{"update"}):
			out.Update++
			action = "update"
		case slices.Equal(a, []string{"delete"}):
			out.Delete++
			action = "delete"
		case slices.Equal(a, []string{"create", "delete"}), slices.Equal(a, []string{"delete", "create"}):
			out.Replace++
			action = "replace"
		case slices.Equal(a, []string{"read"}), slices.Equal(a, []string{"no-op"}):
			continue
		default:
			return Report{}, errInvalid
		}
		item := Resource{Type: resource.Type, Address: resource.Address, Action: action}
		if !safeResource(item) {
			item.Address = resource.Type
			if item.Address == "" {
				item.Address = "resource"
			}
			item.Type = resource.Type
			if item.Type == "" {
				item.Type = "resource"
			}
		}
		if len(out.Resources) < maxResources {
			out.Resources = append(out.Resources, item)
		} else {
			out.Truncated = true
		}
	}
	if !out.Valid(sha) {
		return Report{}, errInvalid
	}
	return out, nil
}

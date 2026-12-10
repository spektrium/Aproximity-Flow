package compiler

import (
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

var storagePart = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`)

func ValidProjectStorageName(name string) bool {
	if len(name) > 200 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !storagePart.MatchString(part) {
			return false
		}
	}
	return true
}

type StorageBinding struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
}

func decodeProjectStorage(job *draft, node *yaml.Node, field string) error {
	sections, err := mapping(node, field)
	if err != nil {
		return err
	}
	if err := rejectKeys(sections, field, map[string]struct{}{"publish": {}, "consume": {}}, nil); err != nil {
		return err
	}
	for _, section := range sections {
		current := field + "." + section.key
		items, err := sequence(section.node, current)
		if err != nil {
			return err
		}
		if len(items) == 0 || len(items) > MaxPrivateFiles {
			return fail(current, section.line, "limit", "Declare from one to eight storage bindings.")
		}
		for _, node := range items {
			values, err := mapping(node, current)
			if err != nil {
				return err
			}
			allowed := map[string]struct{}{"name": {}, "path": {}}
			if section.key == "consume" {
				allowed["version"] = struct{}{}
			}
			if err := rejectKeys(values, current, allowed, nil); err != nil {
				return err
			}
			fields := index(values)
			if fields["name"].node == nil || fields["path"].node == nil {
				return fail(current, node.Line, "required", "A storage binding requires name and path.")
			}
			name, err := boundedString(fields["name"].node, current+".name", 200)
			if err != nil {
				return err
			}
			if !ValidProjectStorageName(name) {
				return fail(current+".name", node.Line, "invalid", "Use a named project object.")
			}
			file, err := privateFilePath(fields["path"].node, current+".path")
			if err != nil {
				return err
			}
			binding := StorageBinding{Name: name, Path: file}
			if section.key == "publish" {
				job.storagePublish = append(job.storagePublish, binding)
				continue
			}
			binding.Version = "latest"
			if item := fields["version"]; item.node != nil {
				value, err := boundedString(item.node, current+".version", 36)
				if err != nil {
					return err
				}
				if value != "latest" {
					id, err := uuid.Parse(value)
					if err != nil || id == uuid.Nil {
						return fail(current+".version", node.Line, "invalid", "Use latest or a version UUID.")
					}
					binding.Version = id.String()
				}
			}
			job.storageConsume = append(job.storageConsume, binding)
		}
	}
	return nil
}

func validateProjectStorage(job *draft) error {
	paths := map[string]bool{}
	names := map[string]bool{}
	for _, out := range job.storagePublish {
		if names[out.Name] {
			return fail("jobs."+job.name+".storage.publish", job.line, "duplicate", "A job publishes each named project object at most once.")
		}
		names[out.Name] = true
	}
	for _, entry := range append(slices.Clone(job.storagePublish), job.storageConsume...) {
		if paths[entry.Path] || slices.Contains(job.artifacts, entry.Path) || slices.Contains(job.dotenv, entry.Path) ||
			slices.ContainsFunc(job.dataPublish, func(out PrivatePublication) bool { return out.Path == entry.Path }) ||
			slices.ContainsFunc(job.dataConsume, func(in PrivateConsumption) bool { return in.Path == entry.Path }) {
			return fail("jobs."+job.name+".storage", job.line, "duplicate", "A storage path must be separate from other job data and artifacts.")
		}
		paths[entry.Path] = true
	}
	return nil
}

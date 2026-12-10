package compiler

import (
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const MaxPrivateFiles = 8

type PrivatePublication struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type PrivateConsumption struct {
	From     string `json:"from"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Required bool   `json:"required"`
}

func privateFilePath(node *yaml.Node, path string) (string, error) {
	file, err := boundedString(node, path, 200)
	if err != nil {
		return "", err
	}
	for _, part := range strings.Split(file, "/") {
		if part == "" || part == "." || part == ".." || part == ".git" || strings.ContainsAny(part, "\\:\x00\r\n") {
			return "", fail(path, node.Line, "path", "Private data paths must name a file inside the workspace.")
		}
	}
	return file, nil
}

func decodePrivateData(job *draft, node *yaml.Node, path string) error {
	items, err := mapping(node, path)
	if err != nil {
		return err
	}
	if err := rejectKeys(items, path, map[string]struct{}{"publish": {}, "consume": {}}, nil); err != nil {
		return err
	}
	for _, item := range items {
		field := path + "." + item.key
		seq, err := sequence(item.node, field)
		if err != nil {
			return err
		}
		if len(seq) == 0 || len(seq) > MaxPrivateFiles {
			return fail(field, item.line, "limit", "Declare from one to eight private files.")
		}
		for _, raw := range seq {
			fields, err := mapping(raw, field)
			if err != nil {
				return err
			}
			keys := map[string]struct{}{"name": {}, "path": {}}
			if item.key == "publish" {
				keys["sensitive"] = struct{}{}
			} else {
				keys["from"] = struct{}{}
				keys["required"] = struct{}{}
			}
			if err := rejectKeys(fields, field, keys, nil); err != nil {
				return err
			}
			values := index(fields)
			nameField, pathField := values["name"], values["path"]
			if nameField.node == nil || pathField.node == nil {
				return fail(field, raw.Line, "required", "Private files require name and path.")
			}
			name, err := ident(nameField.node, field+".name")
			if err != nil {
				return err
			}
			file, err := privateFilePath(pathField.node, field+".path")
			if err != nil {
				return err
			}
			if item.key == "publish" {
				if sensitive := values["sensitive"]; sensitive.node != nil {
					yes, err := boolValue(sensitive.node, field+".sensitive")
					if err != nil {
						return err
					}
					if !yes {
						return fail(field+".sensitive", sensitive.line, "invalid", "Private data is always sensitive.")
					}
				}
				job.dataPublish = append(job.dataPublish, PrivatePublication{Name: name, Path: file})
			} else {
				from := values["from"]
				if from.node == nil {
					return fail(field+".from", raw.Line, "required", "Specify the producer job.")
				}
				producer, err := ident(from.node, field+".from")
				if err != nil {
					return err
				}
				required := true
				if optional := values["required"]; optional.node != nil {
					required, err = boolValue(optional.node, field+".required")
					if err != nil {
						return err
					}
				}
				job.dataConsume = append(job.dataConsume, PrivateConsumption{From: producer, Name: name, Path: file, Required: required})
			}
		}
	}
	return nil
}

func validatePrivateData(job *draft, jobs map[string]*draft) error {
	if len(job.dataPublish)+len(job.dataConsume) == 0 {
		return nil
	}
	field := "jobs." + job.name + ".data"
	names := map[string]bool{}
	paths := map[string]bool{}
	for _, out := range job.dataPublish {
		if names[out.Name] || paths[out.Path] || slices.Contains(job.artifacts, out.Path) || slices.Contains(job.dotenv, out.Path) {
			return fail(field+".publish", job.line, "duplicate", "Private publications must have unique names and paths outside public artifacts and dotenv.")
		}
		names[out.Name], paths[out.Path] = true, true
	}
	for _, in := range job.dataConsume {
		if paths[in.Path] || slices.Contains(job.artifacts, in.Path) || slices.Contains(job.dotenv, in.Path) {
			return fail(field+".consume", job.line, "duplicate", "A private input path cannot overlap another input, publication, public artifact or dotenv.")
		}
		paths[in.Path] = true
		producer := jobs[in.From]
		explicit := slices.ContainsFunc(job.needs, func(need needRef) bool { return need.job == in.From && (!in.Required || !need.optional) })
		if producer == nil || !job.needsSet || !explicit || !slices.ContainsFunc(producer.dataPublish, func(out PrivatePublication) bool { return out.Name == in.Name }) {
			return fail(field+".consume", job.line, "dependency", "A private input must name a declared publication on an explicit dependency. Required inputs need a required dependency.")
		}
	}
	return nil
}

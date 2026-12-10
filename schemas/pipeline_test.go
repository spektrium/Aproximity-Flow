package schemas_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"aproximity.dev/flow/internal/compiler"
)

func TestPipelineEditorSchemaAcceptsCompilerExamples(t *testing.T) {
	schema := pipelineSchema(t)
	var paths []string
	for _, root := range []string{"../examples", "../acceptance"} {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && (strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")) &&
				(root == "../examples" || strings.HasPrefix(entry.Name(), "pipeline")) {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	checked := 0
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := compiler.Compile(source); err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		checked++
		t.Run(path, func(t *testing.T) {
			var value any
			if err := yaml.Unmarshal(source, &value); err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(value); err != nil {
				t.Fatal(err)
			}
		})
	}
	if checked < 12 {
		t.Fatalf("checked only %d real examples", checked)
	}
}

func TestPipelineEditorSchemaRejectsIncompatibleCommandShapes(t *testing.T) {
	schema := pipelineSchema(t)
	for _, source := range []string{
		"version: 4\njobs: {build: {run: echo hi}}\n",
		"version: 1\nstages: [build]\njobs: {build: {stage: build, steps: [{run: [echo hi]}]}}\n",
		"version: 2\njobs: {build: {run: echo hi, steps: [{run: echo second}]}}\n",
		"version: 3\njobs: {build: {steps: [{run: echo hi, uses: tofu.init@1}]}}\n",
		"version: 2\non: {push: {branches: [main], paths: [backend/**]}}\njobs: {build: {image: alpine:3.22, run: echo hi}}\n",
		"version: 3\njobs: {build: {image: alpine:3.22, changes: {include: [], exclude: []}, steps: [{run: echo hi}]}}\n",
	} {
		var value any
		if err := yaml.Unmarshal([]byte(source), &value); err != nil {
			t.Fatal(err)
		}
		if _, err := compiler.Compile([]byte(source)); err == nil || schema.Validate(value) == nil {
			t.Fatalf("compiler and schema must both reject %q", source)
		}
	}
}

func pipelineSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	for _, name := range []string{"pipeline.schema.json", "pipeline-v1.schema.json", "pipeline-v2.schema.json", "pipeline-v3.schema.json"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var root any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&root); err != nil {
			t.Fatal(err)
		}
		if err := c.AddResource(fmt.Sprintf("https://aproximity.dev/flow/%s", name), root); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := c.Compile("https://aproximity.dev/flow/pipeline.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

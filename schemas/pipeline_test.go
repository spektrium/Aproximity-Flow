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

func TestStaticMatrixEditorLimits(t *testing.T) {
	schema := pipelineSchema(t)
	for version := 1; version <= 3; version++ {
		for _, tc := range []struct {
			matrix string
			valid  bool
		}{
			{"{a: [v], b: [v], c: [v], d: [v]}", true},
			{"{a: [v], b: [v], c: [v], d: [v], e: [v]}", false},
			{"{a: [v], b: [v], c: [v], d: [v], e: [v], include: [{a: w,b: w,c: w,d: w,e: w}]}", false},
			{"{a: [v], b: [v], c: [v], d: [v], exclude: [{a: v,b: v,c: v,d: v}], include: [{a: w,b: w,c: w,d: w}]}", true},
			{"{a: [v, v]}", false}, {"{a: []}", false}, {"{a: [Linux]}", false},
			{"{include: [{a: v}]}", false}, {"{from: [environments]}", false},
			{"{axes: [v]}", false}, {"{a: [v], fail_fast: true}", false}, {"{a: [v], max_parallel: 2}", false},
		} {
			source := fmt.Sprintf("version: %d\nstages: [test]\njobs:\n  task:\n    stage: test\n    image: alpine:3.22\n    matrix: %s\n    steps: [{run: 'echo hello'}]\n", version, tc.matrix)
			var doc any
			if err := yaml.Unmarshal([]byte(source), &doc); err != nil {
				t.Fatal(err)
			}
			_, compileErr := compiler.Compile([]byte(source))
			schemaErr := schema.Validate(doc)
			if (compileErr == nil) != tc.valid || (schemaErr == nil) != tc.valid {
				t.Errorf("version %d matrix %s want valid=%t, compile=%v, schema=%v", version, tc.matrix, tc.valid, compileErr, schemaErr)
			}
		}
	}
}

package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func compileV3Text(t *testing.T, source string) Snapshot {
	t.Helper()
	snapshot, err := Compile([]byte(source))
	if invalid, ok := err.(*Invalid); ok {
		t.Fatalf("%s:%d %s %s", invalid.Failures[0].Field, invalid.Failures[0].Line, invalid.Failures[0].Code, invalid.Failures[0].Message)
	}
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func codeOf(err error) string {
	invalid, ok := err.(*Invalid)
	if !ok || len(invalid.Failures) == 0 {
		return ""
	}
	return invalid.Failures[0].Code
}

func TestVersion3ExamplesCompile(t *testing.T) {
	paths, err := filepath.Glob("../../examples/v3/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no version 3 examples")
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			snapshot := compileV3Text(t, string(source))
			if snapshot.CompilerVersion != "3" || snapshot.Digest == "" {
				t.Fatalf("%+v", snapshot.CompilerVersion)
			}
		})
	}
}

func TestVersion3LifecycleAndHooks(t *testing.T) {
	snapshot := compileV3Text(t, `
version: 3
name: Hooks
defaults:
  image: alpine:3.22
  env:
    MODE: default
  before:
    - name: default before
      run: echo before
  after:
    - name: default after
      run: echo after
  finally:
    - name: default finally
      run: echo finally
jobs:
  keep:
    steps:
      - name: main
        run: echo main
  replace:
    before:
      - name: job before
        run: echo job
    steps:
      - name: main
        run: echo main
  disable:
    before: []
    after: []
    finally: []
    steps:
      - name: main
        run: echo main
  extend:
    before:
      inherit: true
      steps:
        - name: extra
          run: echo extra
    steps:
      - name: main
        run: echo main
`)
	if snapshot.CompilerVersion != "3" {
		t.Fatalf("version %s", snapshot.CompilerVersion)
	}
	byName := map[string]Job{}
	for _, job := range snapshot.Jobs {
		byName[job.Name] = job
	}
	keep := phases(byName["keep"].Steps)
	if keep != "before,main,after,finally" {
		t.Fatalf("inherited phases %s", keep)
	}
	if byName["keep"].Env["MODE"] != "default" || byName["keep"].Shell != "sh" {
		t.Fatalf("defaults %+v", byName["keep"])
	}
	if phases(byName["replace"].Steps) != "before,main,after,finally" || byName["replace"].Steps[0].Name != "job before" {
		t.Fatalf("replace %#v", byName["replace"].Steps)
	}
	if phases(byName["disable"].Steps) != "main" {
		t.Fatalf("empty hook did not disable the default: %s", phases(byName["disable"].Steps))
	}
	if byName["extend"].Steps[0].Name != "default before" || byName["extend"].Steps[1].Name != "extra" {
		t.Fatalf("inherit %#v", byName["extend"].Steps)
	}
	if byName["keep"].Steps[0].ExecutionID == "" || byName["keep"].Steps[1].ParentID != "" {
		t.Fatal("execution ids")
	}
	again := compileV3Text(t, `
version: 3
name: Hooks
defaults:
  image: alpine:3.22
  env:
    MODE: default
  before:
    - name: default before
      run: echo before
  after:
    - name: default after
      run: echo after
  finally:
    - name: default finally
      run: echo finally
jobs:
  keep:
    steps:
      - name: main
        run: echo main
  replace:
    before:
      - name: job before
        run: echo job
    steps:
      - name: main
        run: echo main
  disable:
    before: []
    after: []
    finally: []
    steps:
      - name: main
        run: echo main
  extend:
    before:
      inherit: true
      steps:
        - name: extra
          run: echo extra
    steps:
      - name: main
        run: echo main
`)
	if again.Digest != snapshot.Digest {
		t.Fatal("digest is not stable")
	}
}

func TestVersion3RejectsAmbiguousAndInvalidModules(t *testing.T) {
	cases := []struct {
		name string
		code string
		yaml string
	}{
		{"both", "action", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - run: echo hi
        uses: fs.exists@1
        with:
          path: README.md
`},
		{"unknown", "unknown_module", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: not.amodule@1
`},
		{"version", "unknown_module", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: docker.build@9
        with:
          context: .
          tags: [app:1]
`},
		{"required", "required", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: docker.build@1
        with:
          tags: [app:1]
`},
		{"type", "type", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: docker.build@1
        with:
          context: .
          tags: app:1
`},
		{"secret", "secret_reference", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: docker.login@1
        with:
          registry: registry.example.com
          username: bot
          password: literal
`},
		{"context", "context", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: ssh.session@1
        with:
          host: server.example.com
          user: deploy
          pinned_host_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
          auth:
            private_key: ${{ secrets.SSH_KEY }}
        steps:
          - uses: secret.file@1
            with:
              value: ${{ secrets.TOKEN }}
              name: token
`},
		{"output", "unknown_output", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: http.request@1
        with:
          url: https://example.com
          body: ${{ steps.build.outputs.digest }}
      - id: build
        uses: docker.build@1
        with:
          context: .
          tags: [app:1]
`},
		{"retry", "retry", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: tofu.apply@1
        retry:
          attempts: 2
        with:
          plan: plan.bin
          plan_checksum: abc
`},
		{"plugin", "plugin_not_allowed", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: ext.example@1
`},
		{"nesting", "limit", `
version: 3
components:
  a:
    steps:
      - uses: component.b@1
  b:
    steps:
      - uses: component.c@1
  c:
    steps:
      - uses: component.d@1
  d:
    steps:
      - uses: component.e@1
  e:
    steps:
      - run: echo deep
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: component.a@1
`},
		{"cycle", "cycle", `
version: 3
components:
  loop:
    steps:
      - uses: component.loop@1
jobs:
  build:
    image: alpine:3.22
    steps:
      - uses: component.loop@1
`},
		{"script", "expression_in_script", `
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
      - run: echo ${{ inputs.name }}
`},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			_, err := Compile([]byte(item.yaml))
			if codeOf(err) != item.code {
				invalid, _ := err.(*Invalid)
				t.Fatalf("got %v want %s (%v)", codeOf(err), item.code, invalid)
			}
		})
	}
}

func TestVersion3StepLimitAndDockerSocket(t *testing.T) {
	var steps strings.Builder
	for i := 0; i < 65; i++ {
		steps.WriteString("      - run: echo step\n")
	}
	_, err := Compile([]byte(`
version: 3
jobs:
  build:
    image: alpine:3.22
    steps:
` + steps.String()))
	if codeOf(err) != "limit" {
		t.Fatalf("limit %v", err)
	}
	snapshot := compileV3Text(t, `
version: 3
name: Build
on:
  push:
    branches: [main]
jobs:
  build:
    image: alpine:3.22
    steps:
      - id: build
        uses: docker.build@1
        with:
          context: .
          tags: [registry.example.com/app:1]
      - uses: ssh.session@1
        with:
          host: server.example.com
          user: deploy
          pinned_host_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
          auth:
            private_key: ${{ secrets.SSH_KEY }}
        steps:
          - uses: compose.up@1
`)
	job := snapshot.Jobs[0]
	if len(job.Tags) == 0 || job.Tags[len(job.Tags)-1] != "docker-socket" {
		t.Fatalf("tags %v", job.Tags)
	}
	session := job.Steps[1]
	if session.Uses != "ssh.session" || len(session.Children) != 1 || session.Children[0].Context != "ssh" {
		t.Fatalf("session %+v", session)
	}
	if strings.Contains(string(mustJSON(t, job)), "SSH_KEY") && strings.Contains(string(mustJSON(t, job.Steps[1].With)), "BEGIN") {
		t.Fatal("secret value leaked into the plan")
	}
	refs := session.SecretRefs
	if len(refs) != 1 || refs[0].Name != "SSH_KEY" {
		t.Fatalf("refs %+v", refs)
	}
	if AdmitWebhook(snapshot, "refs/heads/main") != "" || AdmitWebhook(snapshot, "refs/heads/dev") != "branch_filtered" {
		t.Fatal("version 3 admission")
	}
}

func phases(steps []Step) string {
	var names []string
	for _, step := range steps {
		names = append(names, step.Phase)
	}
	return strings.Join(names, ",")
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	return []byte(valueString(value))
}

func valueString(value any) string {
	job, ok := value.(Job)
	if ok {
		return job.Name + job.Steps[0].Uses
	}
	step, ok := value.(Step)
	if ok {
		return step.Uses
	}
	return ""
}

func TestJobOutputContractsRejectSensitiveAndUndeclaredDependencies(t *testing.T) {
	for _, tc := range []struct {
		name, dependency, declaration, want string
	}{
		{"missing-needs", "", "{}", "unknown_output"},
		{"sensitive", "    needs: [producer]\n", "{sensitive: true}", "invalid_output"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "version: 3\ndefaults: {image: alpine:3.22}\njobs:\n" +
				"  producer:\n    outputs: {result: '${{ steps.producer-step.outputs.value }}'}\n    steps:\n" +
				"      - id: producer-step\n        run: echo example\n        outputs: {value: " + tc.declaration + "}\n" +
				"  consumer:\n" + tc.dependency + "    steps:\n" +
				"      - env: {RESULT: '${{ needs.producer.outputs.result }}'}\n        run: echo example\n"
			_, err := Compile([]byte(source))
			invalid, ok := err.(*Invalid)
			if !ok || len(invalid.Failures) == 0 || invalid.Failures[0].Code != tc.want {
				t.Fatalf("expected %s, got %+v", tc.want, err)
			}
		})
	}
}

func TestAnsibleRequireHostsIsValidated(t *testing.T) {
	snapshot := compileV3Text(t, `version: 3
jobs:
  deploy:
    image: alpine:3.22
    steps:
      - uses: ansible.playbook@1
        with:
          playbook: site.yml
          require_hosts: all
`)
	if snapshot.Jobs[0].Steps[0].With["require_hosts"] != "all" {
		t.Fatalf("require_hosts %+v", snapshot.Jobs[0].Steps[0].With)
	}
	_, err := Compile([]byte(`version: 3
jobs:
  deploy:
    image: alpine:3.22
    steps:
      - uses: ansible.playbook@1
        with:
          playbook: site.yml
          require_hosts: maybe
`))
	if codeOf(err) != "enum" {
		t.Fatalf("require_hosts validation: %v", err)
	}
}

func TestPlanArtifactWithCustomNameIsPrivate(t *testing.T) {
	_, err := Compile([]byte(`version: 3
jobs:
  plan:
    image: alpine:3.22
    workdir: infra
    artifacts: {paths: [infra/saved.bin]}
    steps:
      - uses: tofu.plan@1
        with: {out: saved.bin}
`))
	invalid, ok := err.(*Invalid)
	if !ok || len(invalid.Failures) == 0 || invalid.Failures[0].Code != "private_artifact" {
		t.Fatalf("expected a private artifact error, got %+v", err)
	}
}

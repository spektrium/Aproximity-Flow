"""Run a destructive variant of the repository test using Go's source overlay.
Only the disposable terraform_data resource from the local fixture is used.
"""
from pathlib import Path
import tempfile, subprocess, json, re, os
fixture = Path('tests/integration/engine_test.go').read_text().split('func bootstrapAdmin(')[1]
os.environ['UX_FIXTURE_PASSWORD'] = re.search(r'"password": "([^"]+)"',fixture)[1]
src = Path('tests/integration/approved_plan_test.go').resolve()
s = src.read_text()
i = s.index('hcl, err :=')
j = s.index('first := workspace()',i)
setup = s[i:j]
s = s[:i]+s[j:]
s = s.replace('run, _, err := queue.CreateRun',setup+'''
    seed := workspace()
    keyForSeed := f.issue(t, true)
    runCLI(seed, keyForSeed.Password, "init", "-input=false", "-no-color")
    runCLI(seed, keyForSeed.Password, "apply", "-auto-approve", "-input=false", "-no-color")
    run, _, err := queue.CreateRun''')
s = s.replace('"plan", "-input=false"', '"plan", "-destroy", "-input=false"')
s = s.replace('evidence.Create != 1 || evidence.Delete != 0','evidence.Create != 0 || evidence.Delete != 1')
s = s.replace('if got := runCLI(second, token, "output", "-raw", "proof"); got != "Flow managed state"', 'if got := runCLI(second, token, "state", "list"); strings.TrimSpace(got) != ""')
s = s.replace('if stale {','''t.Logf("run=%s attempt=%s approval=%s delete=%d digest=%s",run.ID,plan.AttemptID,approvals[0].ID,evidence.Delete,hash)
    if stale {''')
# The original stale case writes an initial empty state. A seeded state
# already has lineage, so advance it through the same managed backend.
a=s.index('lock := uuid.NewString()',s.index('if stale {'))
b=s.index('if err := deployer.DecideApproval',a)
s=s[:a]+'''
        other := workspace()
        changed := strings.Replace(string(hcl), "Flow managed state", "Changed input", 1)
        if err := os.WriteFile(filepath.Join(other,"main.tf"),[]byte(changed),0600); err != nil { t.Fatal(err) }
        runCLI(other, c.Password, "init", "-input=false", "-no-color")
        runCLI(other, c.Password, "apply", "-auto-approve", "-input=false", "-no-color")
        '''+s[b:]
# Use real endpoints and the compiled web app for the automatic approval.
s=s.replace('"aproximity.dev/flow/internal/artifacts"', '"aproximity.dev/flow/internal/artifacts"\n "aproximity.dev/flow/internal/identity"')
start=s.index('if err := deployer.DecideApproval(ctx, f.actor, approvals[0].ID, "approve", "", "test"); err != nil')
end=s.index('if manual {',start)
s=s[:start]+'''
    if !manual {
        web, err := os.OpenRoot("../../web/dist")
        if err != nil { t.Fatal(err) }
        defer web.Close()
        ui := httptest.NewServer(server.NewHandler(server.Options{
            Config: config.Config{Environment:config.EnvDevelopment, RunnerAllowHTTP:true},
            Logger:logger, WebRoot:web, Identity:&identity.Handler{Service:f.store.Accounts, Log:logger},
            Compiler:&compiler.Handler{Store:stored, Log:logger},
            Engine:&engine.Handler{Store:queue, Log:logger}, Deployments:&deploy.Handler{Store:deployer, Log:logger},
        }))
        defer ui.Close()
        browser := exec.CommandContext(ctx,"node","../../artifacts/audit/run-workspace-ux/review-plan.cjs",ui.URL,run.ID.String(),approvals[0].JobID.String(),hash)
        if out,err := browser.CombinedOutput(); err!=nil {t.Fatalf("review: %v %s",err,out)}
    } else '''+s[start:end]+s[end:]
with tempfile.TemporaryDirectory() as temp:
    path = Path(temp)/src.name
    path.write_text(s)
    overlay=Path(temp)/'overlay.json'
    overlay.write_text(json.dumps({'Replace':{str(src):str(path)}}))
    ci = Path('scripts/ci/integration.sh').read_text()
    ci = ci.replace('go test -count=1',f'go test -overlay={overlay} -v -run TestManagedInfrastructurePlanApproval/tofu -count=1')
    subprocess.run(['sh'],input=ci,text=True,check=True)

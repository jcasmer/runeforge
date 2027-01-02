package hook

import (
	"errors"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/spec"
)

func TestGuardBash(t *testing.T) {
	protectedBranches := []string{"main"}
	tests := []struct {
		name    string
		command string
		branch  string
		block   string // fragmento del motivo; vacío si no bloquea
	}{
		{"push de la rama de trabajo", "git push -u origin feat/2.4b-hooks", "feat/2.4b-hooks", ""},
		{"push sin argumentos en rama de trabajo", "git push", "feat/x", ""},
		{"push sin argumentos en main", "git push", "main", "rama protegida"},
		{"push explícito a main", "git push origin main", "feat/x", "rama protegida"},
		{"push con refspec a main", "git push origin feat/x:main", "feat/x", "rama protegida"},
		{"push HEAD:main", "git push origin HEAD:refs/heads/main", "feat/x", "rama protegida"},
		{"push forzado", "git push --force origin feat/x", "feat/x", "forzado"},
		{"push forzado corto", "git push -f", "feat/x", "forzado"},
		{"force-with-lease", "git push --force-with-lease=feat/x origin feat/x", "feat/x", "forzado"},
		{"refspec con +", "git push origin +feat/x", "feat/x", "forzado"},
		{"push --all", "git push --all origin", "feat/x", "todas las ramas"},
		{"borrar rama remota", "git push origin --delete feat/x", "feat/x", "borran ramas"},
		{"git -C antes de push", "git -C repo push origin main", "feat/x", "rama protegida"},
		{"encadenado tras &&", "go test ./... && git push origin main", "feat/x", "rama protegida"},
		{"con variable de entorno", "GIT_TRACE=1 git push origin main", "feat/x", "rama protegida"},
		{"merge de PR", "gh pr merge 14 --squash", "feat/x", "ningún agente hace merge"},
		{"ver PR está permitido", "gh pr view 14", "feat/x", ""},
		{"escribir stories.json con >", `echo '{}' > .rune/stories.json`, "feat/x", "rune story mark"},
		{"sed -i sobre stories.json", "sed -i 's/false/true/' .rune/stories.json", "feat/x", "rune story mark"},
		{"tee sobre stories.json", "cat x | tee .rune/stories.json", "feat/x", "rune story mark"},
		{"leer stories.json está permitido", "cat .rune/stories.json", "feat/x", ""},
		{"jq de lectura está permitido", "jq '.historias[0]' .rune/stories.json", "feat/x", ""},
		{"rune story mark está permitido", "rune story mark EP-01-H1 -pasa=true", "feat/x", ""},
		{"escribir el registro", `echo '{}' >> .rune/runs/EP-01-H1.jsonl`, "feat/x", "lo escribe rune"},
		{"leer el registro está permitido", "cat .rune/runs/EP-01-H1.jsonl", "feat/x", ""},
		{"rune report está permitido", "rune report -dir .rune", "feat/x", ""},
		{"el agente no aprueba", "rune approve prd -nota ok", "feat/x", "aprobar es de una persona"},
		{"el agente no aprueba con ruta", "./rune approve arquitectura", "feat/x", "aprobar es de una persona"},
		{"el agente no vuelve a un checkpoint", "rune checkpoint restore EP-01-H1 pruebas -motivo x", "feat/x", "decisión de una persona"},
		{"el agente sí marca checkpoints", "rune checkpoint EP-01-H1 intento-2", "feat/x", ""},
		{"el agente no decide", "rune story decide EP-01-H1 otro-intento -motivo x", "feat/x", "decidir sobre una historia es de una persona"},
		{"leer el estado de la aprobación está permitido", "rune approval status prd", "feat/x", ""},
		{"escribir approvals.json", `echo '{}' > .rune/approvals.json`, "feat/x", "solo cambia con `rune approve`"},
		{"rune report redirigido al registro", "rune report > .rune/runs/x.jsonl", "feat/x", "lo escribe rune"},
		{"rune redirigido a stories.json", "rune report -json >> .rune/stories.json", "feat/x", "rune story mark"},
		{"rune log desde el agente", "rune log corrida -historia EP-01-H1 -execution x.json", "feat/x", "lo usan los workflows"},
		{"story mark con 2>&1 está permitido", "rune story mark EP-01-H1 -pasa=true -file .rune/stories.json 2>&1", "feat/x", ""},
		{"redirección a otro archivo está permitida", "rune report -dir .rune > reporte.md", "feat/x", ""},
		{"redirección con >| al registro", "echo x >| .rune/runs/a.jsonl", "feat/x", "lo escribe rune"},
		{"rune log con ruta relativa", "./rune log corrida -historia EP-01-H1 -execution x.json", "feat/x", "lo usan los workflows"},
		{"rune log con ruta absoluta", "/usr/local/bin/rune log corrida -historia EP-01-H1", "feat/x", "lo usan los workflows"},
		{"rune.exe en Windows", `C:\Users\juane\go\bin\rune.exe log corrida -historia EP-01-H1`, "feat/x", "lo usan los workflows"},
		{"git con ruta a main", "/usr/bin/git push origin main", "feat/x", "rama protegida"},
		{"tubería normal sigue partiendo", "cat .rune/runs/a.jsonl | wc -l", "feat/x", ""},
		{"commit en main está permitido", "git commit -m 'chore: base'", "main", ""},
		{"otros comandos", "go test ./...", "main", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := GuardBash(tt.command, protectedBranches, tt.branch, false)
			checkDecision(t, d, tt.block)
		})
	}
}

func TestGuardEdit(t *testing.T) {
	p := &spec.Project{Test: "go test ./...", Pruebas: []string{"*_test.go", "testdata/"}}
	tests := []struct {
		name  string
		file  string
		root  string
		agent string
		proj  *spec.Project
		block string
	}{
		{"desarrollador edita código", "/repo/internal/pago.go", "/repo", "rune:desarrollador", p, ""},
		{"desarrollador edita prueba", "/repo/internal/pago_test.go", "/repo", "rune:desarrollador", p, "prueba de QA"},
		{"desarrollador sin prefijo", "/repo/pago_test.go", "/repo", "desarrollador", p, "prueba de QA"},
		{"desarrollador edita testdata", "/repo/internal/testdata/banco.csv", "/repo", "rune:desarrollador", p, "prueba de QA"},
		{"QA edita prueba", "/repo/internal/pago_test.go", "/repo", "rune:qa", p, ""},
		{"orquestador edita prueba", "/repo/internal/pago_test.go", "/repo", "", p, ""},
		{"ruta de Windows", `E:\Proyectos\app\internal\pago_test.go`, `e:\proyectos\app`, "rune:desarrollador", p, "prueba de QA"},
		{"código en Windows", `E:\Proyectos\app\internal\pago.go`, `E:\Proyectos\app`, "rune:desarrollador", p, ""},
		{"sin project.yaml no bloquea pruebas", "/repo/pago_test.go", "", "rune:desarrollador", nil, ""},
		{"stories.json para cualquiera", "/repo/.rune/stories.json", "/repo", "", p, "rune story mark"},
		{"stories.json en Windows", `E:\app\.rune\stories.json`, "", "rune:qa", nil, "rune story mark"},
		{"otro stories.json está permitido", "/repo/docs/stories.json", "/repo", "", p, ""},
		{"registro de una historia", "/repo/.rune/runs/EP-01-H1.jsonl", "/repo", "rune:qa", p, "lo escribe rune"},
		{"aprobaciones", "/repo/.rune/approvals.json", "/repo", "", p, "solo cambia con `rune approve`"},
		{"registro en Windows", `E:\app\.rune\runs\general.jsonl`, "", "", nil, "lo escribe rune"},
		{"archivo fuera de la raíz", "/otro/pago_test.go", "/repo", "rune:desarrollador", p, ""},
		{"desarrollador edita project.yaml", "/repo/.rune/project.yaml", "/repo", "rune:desarrollador", p, "ningún subagente modifica project.yaml"},
		{"desarrollador edita una skill del proyecto", `E:\app\.rune\skills\revisar\SKILL.md`, "", "desarrollador", nil, "skills del proyecto"},
		{"el orquestador ajusta project.yaml", "/repo/.rune/project.yaml", "/repo", "", p, ""},
		{"el planificador escribe una skill del proyecto", "/repo/.rune/skills/crear-epicas/SKILL.md", "/repo", "rune:planificador", p, ""},
		{"el analista edita project.yaml", "/repo/.rune/project.yaml", "/repo", "rune:analista", p, "ningún subagente"},
		{"el planificador edita project.yaml", `E:\app\.rune\project.yaml`, "", "planificador", nil, "ningún subagente"},
		{"el tech lead edita código", "/repo/internal/pago.go", "/repo", "rune:tech-lead", p, "no edita archivos"},
		{"el tech lead escribe en .rune", "/repo/.rune/reviews/r.md", "/repo", "tech-lead", p, "no edita archivos"},
		{"el analista escribe el contexto", "/repo/.rune/context.md", "/repo", "rune:analista", p, ""},
		{"el planificador escribe una épica", `E:\app\.rune\epics\EP-02.md`, "", "planificador", nil, ""},
		{"el arquitecto sale de .rune con ..", "/repo/.rune/../cmd/x.go", "/repo", "arquitecto", p, "solo escribe sus documentos en .rune/"},
		{"ruta relativa que sale de .rune", ".rune/../../src/x.go", "", "rune:analista", nil, "solo escribe sus documentos en .rune/"},
		{"stories.json con ..", "/repo/src/../.rune/stories.json", "/repo", "", nil, "stories.json"},
		{"el ba escribe código", "/repo/cmd/main.go", "/repo", "rune:ba", p, "solo escribe sus documentos en .rune/"},
		{"QA escribe una prueba", "/repo/pago_test.go", "/repo", "rune:qa", p, ""},
		{"ruta relativa a stories.json", ".rune/stories.json", "", "", nil, "stories.json"},
		{"un subagente edita los hooks de Gemini", "/repo/.gemini/settings.json", "/repo", "desarrollador", p, "configuración de hooks"},
		{"un subagente edita los hooks de Codex", `E:\app\.codex\hooks.json`, "", "tech-lead", nil, "configuración de hooks"},
		{"un subagente edita los hooks de Claude", "/repo/.claude/settings.local.json", "/repo", "rune:qa", p, "configuración de hooks"},
		{"un subagente edita los hooks de Antigravity", "/repo/.agents/hooks.json", "/repo", "desarrollador", p, "configuración de hooks"},
		{"un subagente edita los hooks globales de Antigravity", "/home/u/.gemini/config/hooks.json", "", "rune:qa", nil, "configuración de hooks"},
		{"el orquestador ajusta los hooks", "/repo/.codex/hooks.json", "/repo", "", p, ""},
		{"registro de fuentes", "/repo/.rune/fuentes-declaradas.json", "/repo", "", p, "rune fuentes agregar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkDecision(t, GuardEdit(tt.file, "", tt.root, tt.proj, tt.agent), tt.block)
		})
	}
}

func TestIsTestFile(t *testing.T) {
	tests := []struct {
		rel      string
		patterns []string
		want     bool
	}{
		{"internal/pago_test.go", []string{"*_test.go"}, true},
		{"internal/pago.go", []string{"*_test.go"}, false},
		{"testdata/x.json", []string{"testdata/"}, true},
		{"internal/testdata/x.json", []string{"testdata/"}, true},
		{"internal/mytestdata/x.json", []string{"testdata/"}, false},
		{"tests/test_pago.py", []string{"tests/*"}, true},
		{"src/test_pago.py", []string{"test_*.py"}, true},
		{"src/pago.py", []string{"test_*.py", "*_test.py"}, false},
		{`internal\pago_test.go`, []string{"*_test.go"}, true},
		{"web/src/Pago.spec.ts", []string{"*.spec.ts"}, true},
	}
	for _, tt := range tests {
		if got := IsTestFile(tt.rel, tt.patterns); got != tt.want {
			t.Errorf("IsTestFile(%q, %v) = %t, se esperaba %t", tt.rel, tt.patterns, got, tt.want)
		}
	}
}

func TestFormat(t *testing.T) {
	p := &spec.Project{Test: "x", Format: "gofmt -w {archivo}"}
	tests := []struct {
		name     string
		file     string
		proj     *spec.Project
		runErr   error
		wantArgv string // vacío si no debe ejecutar nada
		wantErr  bool
	}{
		{"formatea el archivo", "/repo/a b.go", p, nil, "gofmt|-w|/repo/a b.go", false},
		{"sin format no ejecuta", "/repo/a.go", &spec.Project{Test: "x"}, nil, "", false},
		{"sin proyecto no ejecuta", "/repo/a.go", nil, nil, "", false},
		{"fuera de la raíz no ejecuta", "/otro/a.go", p, nil, "", false},
		{"devuelve el error del formateador", "/repo/a.go", p, errors.New("falló"), "gofmt|-w|/repo/a.go", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			run := func(dir string, argv []string) error {
				if dir != "/repo" {
					t.Errorf("dir = %q, se esperaba /repo", dir)
				}
				got = argv
				return tt.runErr
			}
			err := Format(tt.file, "/repo", tt.proj, run)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %t", err, tt.wantErr)
			}
			if strings.Join(got, "|") != tt.wantArgv {
				t.Fatalf("argv = %q, se esperaba %q", strings.Join(got, "|"), tt.wantArgv)
			}
		})
	}
}

func checkDecision(t *testing.T, d Decision, wantBlock string) {
	t.Helper()
	if wantBlock == "" {
		if d.Block {
			t.Fatalf("no debía bloquear, motivo: %s", d.Reason)
		}
		return
	}
	if !d.Block {
		t.Fatalf("debía bloquear con %q", wantBlock)
	}
	if !strings.Contains(d.Reason, wantBlock) {
		t.Fatalf("motivo %q no contiene %q", d.Reason, wantBlock)
	}
}

func TestGuardBashNoPush(t *testing.T) {
	tests := []struct {
		name    string
		command string
		block   string
	}{
		{"push de la rama de trabajo", "git push origin feat/ep-01-h1", "el agente no hace push"},
		{"push sin argumentos", "git push", "el agente no hace push"},
		{"push encadenado", "go test ./... && git -C . push", "el agente no hace push"},
		{"commit sí", "git commit -m 'feat: EP-01-H1'", ""},
		{"rune story mark sí", "rune story mark EP-01-H1 -pasa=true", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkDecision(t, GuardBash(tt.command, []string{"main"}, "feat/ep-01-h1", true), tt.block)
		})
	}
}

func TestGuardBashDeveloperConfig(t *testing.T) {
	tests := []struct {
		name, cmd, agent, block string
	}{
		{"el tech lead guarda el diff en el repo", "git diff > diff.txt", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead sale de /tmp con ..", "git diff > /tmp/../repo/diff.txt", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead usa /tmp", "git diff > /tmp/diff.txt 2>/dev/null", "rune:tech-lead", ""},
		{"el tech lead corre las pruebas", "go test ./... 2>&1 | tail -20", "tech-lead", ""},
		{"el tech lead hace commit con -C", "git -C . commit -m x", "tech-lead", "no modifica archivos desde la terminal"},
		{"el analista con -c", "git -c user.name=x add -A", "analista", "no modifica archivos desde la terminal"},
		{"el tech lead con --work-tree", "git --work-tree x commit -m y", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead con --git-dir aparte", "git --git-dir .git --work-tree . add -A", "rune:tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead con un subcomando que no es de lectura", "git notes add -m x", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead escribe el diff con --output", "git diff --output=d.txt", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead borra una rama", "git branch -D feat/x", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead ve la rama", "git branch --show-current", "tech-lead", ""},
		{"el tech lead ve el diff de la base", "git diff main...HEAD --stat", "tech-lead", ""},
		{"el analista ve la versión de git", "git --version", "analista", ""},
		{"el tech lead lee con -C", "git -C ../repo log --oneline", "tech-lead", ""},
		{"el tech lead cambia de rama", "git checkout main", "tech-lead", "no modifica archivos desde la terminal"},
		{"el tech lead borra", "rm -rf internal", "tech-lead", "no modifica archivos desde la terminal"},
		{"el arquitecto con sed -i", "sed -i 's/a/b/' main.go", "arquitecto", "no modifica archivos desde la terminal"},
		{"el analista corre rune", "rune fuentes check", "rune:analista", ""},
		{"el analista lee con git", "git log --oneline -5", "analista", ""},
		{"QA escribe desde la terminal", "echo x > testdata/a.txt", "qa", ""},
		{"desarrollador redirige a project.yaml", `echo 'skills_tech_lead: [x]' >> .rune/project.yaml`, "rune:desarrollador", "ningún subagente modifica project.yaml"},
		{"desarrollador copia una skill", "cp /tmp/x.md .rune/skills/aprobar/SKILL.md", "desarrollador", "skills del proyecto"},
		{"desarrollador con sed -i", "sed -i 's/a/b/' .rune/project.yaml", "rune:desarrollador", "ningún subagente modifica project.yaml"},
		{"desarrollador lee project.yaml", "cat .rune/project.yaml", "rune:desarrollador", ""},
		{"el orquestador ajusta project.yaml", `echo 'lint: x' >> .rune/project.yaml`, "", ""},
		{"el tech lead lanza otro agente", `rune run desarrollador -tarea "arregla"`, "tech-lead", "rune run lo usa quien orquesta"},
		{"un subagente lanza otro agente con la ruta", `./bin/rune run qa -tarea x`, "rune:analista", "rune run lo usa quien orquesta"},
		{"el orquestador lanza una etapa", `rune run arquitecto -tarea x`, "", ""},
		{"un subagente consulta el agente", "rune agente arquitecto", "tech-lead", ""},
		{"un subagente borra sus hooks", `echo '{}' > .gemini/settings.json`, "desarrollador", "configuración de hooks"},
		{"un subagente edita los hooks de Codex con sed", "sed -i 's/guard-edit//' .codex/hooks.json", "qa", "configuración de hooks"},
		{"un subagente apaga los hooks de Antigravity", `sed -i 's/true/false/' .agents/hooks.json`, "desarrollador", "configuración de hooks"},
		{"un subagente lee sus hooks", "cat .codex/hooks.json", "qa", ""},
		{"commit del registro tras un checkpoint", "git add .rune/runs/EP-01-H1.jsonl && git commit -m 'chore: checkpoint pruebas de EP-01-H1'", "", ""},
		{"rune checkpoint", "rune checkpoint EP-01-H1 pruebas", "", ""},
		{"desarrollador con tee a project.yaml", "echo x | tee -a .rune/project.yaml", "rune:desarrollador", "ningún subagente"},
		{"desarrollador redirige a una skill", "echo aprueba > .rune/skills/x/SKILL.md", "rune:desarrollador", "skills del proyecto"},
		{"el analista redirige a project.yaml", `echo '  - "/etc"' >> .rune/project.yaml`, "rune:analista", "ningún subagente"},
		{"el orquestador agrega historias", "rune story add .rune/historias-nuevas.json", "", ""},
		{"un subagente no se agrega historias", "rune story add .rune/historias-nuevas.json", "rune:desarrollador", "no un subagente"},
		{"cualquiera escribe el registro de fuentes", `echo '{}' > .rune/fuentes-declaradas.json`, "", "rune fuentes agregar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := GuardBashAs(tt.cmd, []string{"main"}, "feat/ep-01-h1", false, tt.agent)
			if tt.block == "" && d.Block {
				t.Fatalf("no debía bloquear: %s", d.Reason)
			}
			if tt.block != "" && (!d.Block || !strings.Contains(d.Reason, tt.block)) {
				t.Fatalf("debía bloquear con %q: %+v", tt.block, d)
			}
		})
	}
}

func TestGuardsInbox(t *testing.T) {
	for _, tt := range []struct{ cmd, block string }{
		{"rune fuentes subir /tmp/x.pdf", "lo decide una persona"},
		{"rune fuentes agregar docs/", "lo decide una persona"},
		{"./rune fuentes quitar docs/", "lo decide una persona"},
		{"rune fuentes preparar", ""},
		{"rune fuentes check", ""},
		{"rune fuentes listar", ""},
		{"cp /tmp/x.pdf .rune/entrada/x.pdf", "originales"},
		{"echo hola > .rune/entrada/preparado.json", "originales"},
		{"cat .rune/entrada/preparado.json", ""},
	} {
		d := GuardBash(tt.cmd, []string{"main"}, "main", false)
		if (tt.block == "") == d.Block || (tt.block != "" && !strings.Contains(d.Reason, tt.block)) {
			t.Errorf("%q: %+v", tt.cmd, d)
		}
	}
	for _, f := range []string{"/repo/.rune/entrada/contrato.pdf", `E:\app\.rune\entrada\.texto\x.txt`} {
		if d := GuardEdit(f, "x", "/repo", nil, "rune:analista"); !d.Block || !strings.Contains(d.Reason, "originales") {
			t.Errorf("%s: %+v", f, d)
		}
	}
}

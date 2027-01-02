package runeforge

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/spec"
)

// TestGitHubTemplatesLeastPrivilege revisa las reglas de seguridad de los
// workflows que copia rune init -github.
func TestGitHubTemplatesLeastPrivilege(t *testing.T) {
	src := GitHubTemplates()
	workflows, err := fs.Glob(src, "workflows/*.yml")
	if err != nil || len(workflows) != 3 {
		t.Fatalf("se esperaban 3 workflows, hay %v (%v)", workflows, err)
	}
	for _, w := range workflows {
		data, err := fs.ReadFile(src, w)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, "\npermissions:\n  contents: read\n") {
			t.Errorf("%s: los permisos por defecto deben ser contents: read", w)
		}
		for _, forbidden := range []string{"workflows: write", "administration:", "pull_request_target", "github_token: ${{"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s: no debe contener %q", w, forbidden)
			}
		}
		if strings.Contains(text, "contents: write") && !strings.Contains(text, "persist-credentials: false") {
			t.Errorf("%s: un workflow que escribe debe hacer checkout sin credenciales guardadas", w)
		}
		if leak := sharedEnvLeak(text); leak != "" {
			t.Errorf("%s: %q está en un env compartido; los tokens y secretos van solo en el paso que los usa", w, leak)
		}
		if !strings.Contains(text, `plugins: "rune@runeforge"`) {
			t.Errorf("%s: debe instalar el plugin desde el marketplace", w)
		}
	}
	if _, err := fs.Stat(src, "ISSUE_TEMPLATE/historia.yml"); err != nil {
		t.Fatal("falta la plantilla de issue")
	}
}

func TestProjectTemplateIsACopy(t *testing.T) {
	a := ProjectTemplate()
	if len(a) == 0 {
		t.Fatal("la plantilla de project.yaml está vacía")
	}
	a[0] = 'X'
	if ProjectTemplate()[0] == 'X' {
		t.Fatal("ProjectTemplate debe devolver una copia")
	}
}

// sharedEnvLeak busca un token o secreto en el env del workflow (columna 0) o
// de un job (4 espacios). Ese env llega a todos los pasos, también al del
// agente, que tiene Bash y lee texto de terceros.
func sharedEnvLeak(workflow string) string {
	inEnv := false
	envIndent := 0
	for _, line := range strings.Split(workflow, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if trimmed == "env:" && (indent == 0 || indent == 4) {
			inEnv, envIndent = true, indent
			continue
		}
		if inEnv && indent <= envIndent {
			inEnv = false
		}
		if inEnv {
			lower := strings.ToLower(trimmed)
			if strings.Contains(lower, "secrets.") || strings.Contains(lower, "token") {
				return trimmed
			}
		}
	}
	return ""
}

func TestSharedEnvLeak(t *testing.T) {
	tests := []struct {
		name     string
		workflow string
		leak     bool
	}{
		{"token en el env del job", "jobs:\n  a:\n    env:\n      GH_TOKEN: ${{ github.token }}\n    steps:\n", true},
		{"secreto en el env del workflow", "env:\n  KEY: ${{ secrets.ANTHROPIC_API_KEY }}\njobs:\n", true},
		{"solo datos en el env del job", "jobs:\n  a:\n    env:\n      ISSUE: ${{ github.event.issue.number }}\n    steps:\n", false},
		{"token en el env de un paso", "jobs:\n  a:\n    steps:\n      - name: x\n        env:\n          GH_TOKEN: ${{ github.token }}\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sharedEnvLeak(tt.workflow) != ""; got != tt.leak {
				t.Fatalf("leak = %t, se esperaba %t", got, tt.leak)
			}
		})
	}
}

// TestReleaseWorkflow revisa el workflow que publica los binarios: solo una
// etiqueta lo dispara, escribe solo en su job y el token va en un paso.
func TestReleaseWorkflow(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"tags: [\"v*\"]", "\npermissions:\n  contents: read\n", "persist-credentials: false", "La etiqueta coincide con plugin.json", "go test ./...", "checksums.txt"} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q", want)
		}
	}
	for _, forbidden := range []string{"pull_request", "workflow_dispatch", "secrets."} {
		if strings.Contains(text, forbidden) {
			t.Errorf("no debe contener %q", forbidden)
		}
	}
	if leak := sharedEnvLeak(text); leak != "" {
		t.Errorf("%q está en un env compartido", leak)
	}
	for _, target := range []string{"windows/amd64", "darwin/arm64", "linux/amd64"} {
		if !strings.Contains(text, target) {
			t.Errorf("falta compilar %s", target)
		}
	}
	if !strings.Contains(text, "git merge-base --is-ancestor") {
		t.Error("solo se publica un commit que ya está en main")
	}
	// Solo el job que publica puede escribir, y no compila: sube lo que armó
	// el job sin permisos.
	compilar, publicar, ok := strings.Cut(text, "\n  publicar:")
	if !ok || strings.Contains(compilar, "contents: write") || !strings.Contains(publicar, "contents: write") || strings.Contains(publicar, "go build") || strings.Contains(publicar, "actions/checkout") {
		t.Error("contents: write va solo en el job publicar, que no compila ni hace checkout")
	}
	// Las acciones van fijadas por commit: una etiqueta se puede mover.
	for _, line := range strings.Split(text, "\n") {
		if _, ref, found := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- ")), "uses: "); found {
			at := strings.LastIndex(ref, "@")
			if at < 0 {
				t.Errorf("%q no dice qué versión usa", ref)
				continue
			}
			if sha := strings.Fields(ref[at+1:]); len(sha) == 0 || len(sha[0]) != 40 {
				t.Errorf("%q no está fijada por commit", ref)
			}
		}
	}
}

// TestDomainTemplate revisa que la plantilla de dominio tenga el formato que
// lee rune: si el analista la sigue, rune dominio check la acepta.
func TestDomainTemplate(t *testing.T) {
	data, err := os.ReadFile("templates/dominio.md")
	if err != nil {
		t.Fatal(err)
	}
	d, errs := spec.ParseDomain(data)
	if len(errs) != 0 || len(d.Reglas) != 1 || d.Reglas[0].ID != "RN-01" || d.Reglas[0].Fuente == "" {
		t.Fatalf("plantilla de dominio: %+v %v", d, errs)
	}
}

// TestReviewRetry revisa la red de seguridad de la revisión: si la primera
// sesión termina sin veredicto, o falla, el workflow la intenta una vez más.
// Vale para la revisión de este repo y para la plantilla que copia rune init.
func TestReviewRetry(t *testing.T) {
	for _, path := range []string{".github/workflows/revision.yml", "templates/github/workflows/rune-revision.yml"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		first, rest, ok := strings.Cut(text, "id: reintento")
		if !ok {
			t.Errorf("%s: falta el reintento", path)
			continue
		}
		if !strings.Contains(first, "id: claude\n        if: steps.cred.outputs.ok == 'true'\n        continue-on-error: true") {
			t.Errorf("%s: el primer intento no puede cortar el job", path)
		}
		if !strings.Contains(rest[:300], "hashFiles('rune-review.md') == ''") {
			t.Errorf("%s: el reintento corre solo si no hay veredicto", path)
		}
		if strings.Count(text, "anthropics/claude-code-action") != 2 {
			t.Errorf("%s: un intento y un solo reintento", path)
		}
		if !strings.Contains(text, "steps.reintento.outputs.execution_file") {
			t.Errorf("%s: el artefacto guarda también la sesión del reintento", path)
		}
		if !strings.Contains(text, "run: rune review check rune-review.md") {
			t.Errorf("%s: el veredicto lo decide rune review check", path)
		}
	}
}

// TestFlowSkillsForeground revisa que los flujos que delegan en subagentes
// pidan esperarlos: un subagente en segundo plano deja a un workflow sin
// resultado, porque nadie retoma la sesión.
func TestFlowSkillsForeground(t *testing.T) {
	for _, name := range []string{"feature", "historia", "epica", "revisar-pr"} {
		data, err := os.ReadFile("skills/" + name + "/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "run_in_background: false") {
			t.Errorf("%s: falta la regla de correr los subagentes en primer plano", name)
		}
	}
}

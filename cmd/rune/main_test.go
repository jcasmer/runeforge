package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/runlog"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{"sin argumentos", nil, 2, "Uso:"},
		{"comando desconocido", []string{"volar"}, 2, "comando desconocido"},
		{"versión", []string{"version"}, 0, "."},
		{"ejemplo válido", []string{"validate", "-dir", "../../examples/minimal/.rune", "-skills", "../../skills"}, 0, "es válido"},
		{"carpeta inexistente", []string{"validate", "-dir", "no-existe", "-skills", "../../skills"}, 1, "no hay épicas"},
		{"story sin subcomando", []string{"story"}, 2, "Uso: rune story mark"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.wantCode {
				t.Fatalf("código %d, se esperaba %d (salida: %s%s)", code, tt.wantCode, out.String(), errOut.String())
			}
			if all := out.String() + errOut.String(); !strings.Contains(all, tt.wantOut) {
				t.Fatalf("la salida %q no contiene %q", all, tt.wantOut)
			}
		})
	}
}

func TestInitDoesNotOverwrite(t *testing.T) {
	root := t.TempDir()
	var out, errOut bytes.Buffer
	if code := run([]string{"init", "-root", root}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("init falló: %s", errOut.String())
	}
	if data, _ := os.ReadFile(filepath.Join(root, ".gitignore")); !strings.Contains(string(data), ".rune/.*.tmp") {
		t.Fatalf("init ignora los temporales de .rune: %q", data)
	}
	path := filepath.Join(root, ".rune", "project.yaml")
	if err := os.WriteFile(path, []byte("test: make test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"init", "-root", root}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(out.String(), "ya existe") {
		t.Fatalf("el segundo init debía avisar que ya existe: %s", out.String())
	}
	if data, _ := os.ReadFile(path); string(data) != "test: make test\n" {
		t.Fatal("init no debe sobrescribir project.yaml")
	}
}

func TestStoryMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stories.json")
	content := `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3}]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := run([]string{"story", "mark", "EP-01-H1", "-pasa=false", "-file", path}, strings.NewReader(""), &out, &errOut)
	if code != 3 || !strings.Contains(errOut.String(), "tope de intentos") {
		t.Fatalf("se esperaba el código 3 por tope de intentos, llegó %d: %s", code, errOut.String())
	}
}

func TestCover(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "cover.out")
	// 3 de 4 sentencias cubiertas: 75%.
	if err := os.WriteFile(profile, []byte("mode: set\na.go:1.1,2.2 3 1\na.go:3.1,4.2 1 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"sobre el mínimo", []string{"cover", "-min", "70", profile}, 0, "75.0%"},
		{"bajo el mínimo", []string{"cover", "-min", "80", profile}, 1, "bajo el mínimo"},
		{"sin -min", []string{"cover", profile}, 2, "Uso"},
		{"perfil inexistente", []string{"cover", "-min", "50", filepath.Join(dir, "no.out")}, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.wantCode || !strings.Contains(out.String()+errOut.String(), tt.want) {
				t.Fatalf("código %d (se esperaba %d), salida %q", code, tt.wantCode, out.String()+errOut.String())
			}
		})
	}
}

func TestCoverBase(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := write("base.out", "mode: set\na.go:1.1,2.2 1 1\na.go:3.1,4.2 1 0\n")                   // 50%
	up := write("up.out", "mode: set\na.go:1.1,2.2 1 1\na.go:3.1,4.2 1 1\n")                       // 100%
	same := write("same.out", "mode: set\na.go:1.1,2.2 2 1\na.go:3.1,4.2 2 0\n")                   // 50%
	down := write("down.out", "mode: set\na.go:1.1,2.2 1 1\na.go:3.1,4.2 1 0\nb.go:1.1,2.2 2 0\n") // 25%

	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"sube", []string{"cover", "-base", base, up}, 0, "base 50.0%"},
		{"igual", []string{"cover", "-base", base, same}, 0, "50.0%"},
		{"baja", []string{"cover", "-base", base, down}, 1, "la cobertura bajó"},
		{"mínimo y base a la vez", []string{"cover", "-min", "90", "-base", base, up}, 0, "mínimo 90.0%"},
		{"cumple la base pero no el mínimo", []string{"cover", "-min", "90", "-base", base, same}, 1, "bajo el mínimo"},
		{"base inexistente", []string{"cover", "-base", filepath.Join(dir, "no.out"), up}, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.wantCode || !strings.Contains(out.String()+errOut.String(), tt.want) {
				t.Fatalf("código %d (se esperaba %d), salida %q", code, tt.wantCode, out.String()+errOut.String())
			}
		})
	}
}

func TestReviewCheck(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name     string
		review   string
		wantCode int
	}{
		{"aprobada", "## Veredicto\nAprobada\n", 0},
		{"con hallazgos", "## Veredicto\nCon hallazgos bloqueantes\n", 1},
		{"sin veredicto", "# Revisión\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(dir, strings.ReplaceAll(tt.name, " ", "-")+".md")
			if err := os.WriteFile(p, []byte(tt.review), 0o644); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			if code := run([]string{"review", "check", p}, strings.NewReader(""), &out, &errOut); code != tt.wantCode {
				t.Fatalf("código %d, se esperaba %d: %s", code, tt.wantCode, errOut.String())
			}
		})
	}
}

func TestInitGitHub(t *testing.T) {
	root := t.TempDir()
	custom := filepath.Join(root, ".github", "workflows", "rune-revision.yml")
	if err := os.MkdirAll(filepath.Dir(custom), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(custom, []byte("mío"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	if code := run([]string{"init", "-root", root, "-github"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("init -github falló: %s", errOut.String())
	}
	for _, f := range []string{
		".rune/project.yaml",
		".github/workflows/rune-desarrollo.yml",
		".github/workflows/rune-correccion.yml",
		".github/ISSUE_TEMPLATE/historia.yml",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
			t.Errorf("falta %s: %v", f, err)
		}
	}
	if data, _ := os.ReadFile(custom); string(data) != "mío" {
		t.Fatal("init -github no debe sobrescribir un workflow existente")
	}
	if !strings.Contains(out.String(), "rune:historia") {
		t.Fatal("init -github debe recordar lo que falta configurar en GitHub")
	}
}

func TestStoryIDAndStatus(t *testing.T) {
	dir := t.TempDir()
	issue := filepath.Join(dir, "issue.md")
	stories := filepath.Join(dir, "stories.json")
	if err := os.WriteFile(issue, []byte("### Id de la historia\n\nEP-01-H1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stories, []byte(`{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"id desde issue", []string{"story", "id", "-issue", issue}, 0, "EP-01-H1"},
		{"id desde rama", []string{"story", "id", "-branch", "feat/ep-02-h3"}, 0, "EP-02-H3"},
		{"rama que no es de historia", []string{"story", "id", "-branch", "main"}, 1, "no es de una historia"},
		{"id sin origen", []string{"story", "id"}, 2, "Uso"},
		{"status en el tope", []string{"story", "status", "EP-01-H1", "-file", stories}, 3, "tope"},
		{"status inexistente", []string{"story", "status", "EP-09-H1", "-file", stories}, 2, "no existe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.wantCode || !strings.Contains(out.String()+errOut.String(), tt.want) {
				t.Fatalf("código %d (se esperaba %d), salida %q", code, tt.wantCode, out.String()+errOut.String())
			}
		})
	}
}

func TestDoctorCLI(t *testing.T) {
	root := t.TempDir()
	var out, errOut bytes.Buffer
	if code := run([]string{"doctor", "-root", root}, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(out.String(), "FALTA") {
		t.Fatalf("un proyecto vacío no está listo: código %d, salida %q", code, out.String())
	}

	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := "test: go test ./...\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n"
	if err := os.MkdirAll(filepath.Join(root, ".rune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".rune", "project.yaml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"doctor", "-root", root}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(out.String(), "está listo") {
		t.Fatalf("con git, project.yaml y go, el proyecto está listo: código %d, salida %q", code, out.String())
	}
}

func TestStoryLifecycleCLI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stories.json")
	content := `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"pendiente al inicio", []string{"story", "status", "EP-01-H1", "-file", path}, 1, "0 de 3"},
		{"primer intento falla", []string{"story", "mark", "EP-01-H1", "-pasa=false", "-file", path}, 0, "intentos=1"},
		{"segundo intento pasa", []string{"story", "mark", "EP-01-H1", "-pasa=true", "-file", path}, 0, "pasa=true intentos=2"},
		{"ya pasó", []string{"story", "status", "EP-01-H1", "-file", path}, 0, "pasó en 2"},
		{"no se vuelve a marcar", []string{"story", "mark", "EP-01-H1", "-pasa=true", "-file", path}, 1, "ya pasó"},
		{"mark sin id", []string{"story", "mark"}, 2, "Uso"},
		{"status sin id", []string{"story", "status"}, 2, "Uso"},
		{"subcomando desconocido", []string{"story", "borrar"}, 2, "Uso"},
	}
	for _, s := range steps {
		var out, errOut bytes.Buffer
		code := run(s.args, strings.NewReader(""), &out, &errOut)
		if code != s.wantCode || !strings.Contains(out.String()+errOut.String(), s.want) {
			t.Fatalf("%s: código %d (se esperaba %d), salida %q", s.name, code, s.wantCode, out.String()+errOut.String())
		}
	}
}

func TestRunLogCLI(t *testing.T) {
	dir := t.TempDir()
	stories := filepath.Join(dir, "stories.json")
	if err := os.WriteFile(stories, []byte(`{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	execution := filepath.Join(dir, "execution.json")
	if err := os.WriteFile(execution, []byte(`[{"type":"result","total_cost_usd":0.8,"duration_ms":120000,"num_turns":25}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"reporte vacío", []string{"report", "-dir", dir}, 0, "No hay registros"},
		{"intento que pasa", []string{"story", "mark", "EP-01-H1", "-pasa=true", "-file", stories}, 0, "intentos=1"},
		{"corrida", []string{"log", "corrida", "-historia", "EP-01-H1", "-execution", execution, "-dir", dir}, 0, "25 turnos"},
		{"reporte", []string{"report", "-dir", dir}, 0, "| EP-01-H1 | sí | 1 | 0 | 0 | 1 | US$ 0.80 | 2m0s | 25 |"},
		{"reporte en JSON", []string{"report", "-dir", dir, "-json"}, 0, `"costo_usd": 0.8`},
		{"log sin subcomando", []string{"log"}, 2, "Uso"},
		{"corrida sin historia", []string{"log", "corrida", "-execution", execution}, 2, "Uso"},
		{"ejecución inexistente", []string{"log", "corrida", "-historia", "EP-01-H1", "-execution", filepath.Join(dir, "no.json"), "-dir", dir}, 1, ""},
	}
	for _, s := range steps {
		var out, errOut bytes.Buffer
		code := run(s.args, strings.NewReader(""), &out, &errOut)
		if code != s.wantCode || !strings.Contains(out.String()+errOut.String(), s.want) {
			t.Fatalf("%s: código %d (se esperaba %d), salida %q", s.name, code, s.wantCode, out.String()+errOut.String())
		}
	}
}

func TestUIRejectsNonLocalAddress(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:7777", ":7777", "192.168.1.10:7777"} {
		var out, errOut bytes.Buffer
		if code := run([]string{"ui", "-addr", addr}, strings.NewReader(""), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "solo escucha en la máquina local") {
			t.Errorf("%s: código %d, salida %q", addr, code, errOut.String())
		}
	}
}

func TestNewUIServer(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".rune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".rune", "stories.json"), []byte(`{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, hub, err := newUIServer("127.0.0.1:0", root, t.TempDir())
	if err != nil || hub.Root() == "" {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"EP-01-H1"`) {
		t.Fatalf("código %d: %s", rec.Code, rec.Body.String())
	}
	if _, h, err := newUIServer("127.0.0.1:0", root, "relativa"); err != nil || h.RecentFile != "" {
		t.Fatalf("una carpeta relativa no guarda recientes: %v %q", err, h.RecentFile)
	}
	if _, _, err := newUIServer("0.0.0.0:7777", root, t.TempDir()); err == nil {
		t.Fatal("una dirección pública debe rechazarse")
	}
}

func TestRunCmd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no está instalado")
	}
	out, err := runCmd("git")(t.TempDir(), "--version")
	if err != nil || !strings.HasPrefix(out, "git version") {
		t.Fatalf("git --version: %q %v", out, err)
	}
	if _, err := runCmd("git")(t.TempDir(), "no-es-un-comando"); err == nil {
		t.Fatal("un comando que falla devuelve error")
	}
}

func TestApproveAndDecideCLI(t *testing.T) {
	dir := t.TempDir()
	runeDir := filepath.Join(dir, ".rune")
	if err := os.MkdirAll(runeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stories := filepath.Join(runeDir, "stories.json")
	if err := os.WriteFile(stories, []byte(`{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3},{"id":"EP-01-H2","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":1}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	prd := filepath.Join(runeDir, "prd.md")
	if err := os.WriteFile(prd, []byte("# PRD v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"falta la aprobación", []string{"approval", "status", "prd", "-dir", runeDir}, 1, "falta"},
		{"aprobar", []string{"approve", "prd", "-dir", runeDir, "-por", "Juan", "-nota", "fase 1"}, 0, "prd aprobado por Juan"},
		{"aprobada", []string{"approval", "status", "prd", "-dir", runeDir}, 0, "aprobado por Juan"},
		{"arquitectura sin documento", []string{"approve", "arquitectura", "-dir", runeDir, "-por", "Juan"}, 1, "no hay nada que aprobar"},
		{"etapa desconocida", []string{"approval", "status", "deploy", "-dir", runeDir}, 2, "etapa desconocida"},
		{"approve sin etapa", []string{"approve"}, 2, "Uso"},
		{"approval sin status", []string{"approval", "prd"}, 2, "Uso"},
		{"otro intento", []string{"story", "decide", "EP-01-H1", "otro-intento", "-motivo", "mock nuevo", "-por", "Juan", "-file", stories}, 0, "guardado en tu copia"},
		{"status con tope ampliado", []string{"story", "status", "EP-01-H1", "-file", stories}, 1, "3 de 4"},
		{"replanear", []string{"story", "decide", "EP-01-H2", "replanear", "-motivo", "criterios ambiguos", "-por", "Juan", "-file", stories}, 0, "replanear"},
		{"status replanear", []string{"story", "status", "EP-01-H2", "-file", stories}, 4, "planificador"},
		{"descartar", []string{"story", "decide", "EP-01-H2", "descartar", "-motivo", "ya no aplica", "-por", "Juan", "-file", stories}, 0, "Estado: descartada."},
		{"status descartada", []string{"story", "status", "EP-01-H2", "-file", stories}, 5, "descartada"},
		{"decidir sin motivo", []string{"story", "decide", "EP-01-H1", "replanear", "-file", stories}, 1, "motivo"},
		{"decide sin decisión", []string{"story", "decide", "EP-01-H1"}, 2, "Uso"},
	}
	for _, s := range steps {
		var out, errOut bytes.Buffer
		code := run(s.args, strings.NewReader(""), &out, &errOut)
		if code != s.wantCode || !strings.Contains(out.String()+errOut.String(), s.want) {
			t.Fatalf("%s: código %d (se esperaba %d), salida %q", s.name, code, s.wantCode, out.String()+errOut.String())
		}
	}

	if err := os.WriteFile(prd, []byte("# PRD v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"approval", "status", "prd", "-dir", runeDir}, strings.NewReader(""), &out, &errOut); code != 3 || !strings.Contains(out.String(), "venció") {
		t.Fatalf("si el PRD cambia, la aprobación vence (3): %d %q", code, out.String())
	}
}

func TestCheckpointCLI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no está instalado")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Juan")
	git("config", "user.email", "juan@example.com")
	if err := os.MkdirAll(filepath.Join(root, ".rune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".rune", "stories.json"), []byte(`{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":1}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "base")
	git("checkout", "-q", "-b", "feat/ep-01-h1")
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "pruebas")

	steps := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"lista vacía", []string{"checkpoint", "list", "EP-01-H1", "-root", root}, 0, "no tiene checkpoints"},
		{"crear", []string{"checkpoint", "EP-01-H1", "pruebas", "-root", root}, 0, "checkpoint pruebas en"},
		{"nombre inválido", []string{"checkpoint", "EP-01-H1", "Mi Punto", "-root", root}, 1, "nombre de checkpoint inválido"},
		{"lista", []string{"checkpoint", "list", "EP-01-H1", "-root", root}, 0, "pruebas"},
		{"restore sin motivo", []string{"checkpoint", "restore", "EP-01-H1", "pruebas", "-root", root}, 1, "motivo"},
		{"restore sin cambios", []string{"checkpoint", "restore", "EP-01-H1", "pruebas", "-root", root, "-motivo", "m", "-por", "Juan"}, 1, "ya están como en pruebas"},
		{"restore sin nombre", []string{"checkpoint", "restore", "EP-01-H1"}, 2, "Uso"},
		{"sin argumentos", []string{"checkpoint"}, 2, "Uso"},
	}
	for _, s := range steps {
		var out, errOut bytes.Buffer
		code := run(s.args, strings.NewReader(""), &out, &errOut)
		if code != s.wantCode || !strings.Contains(out.String()+errOut.String(), s.want) {
			t.Fatalf("%s: código %d (se esperaba %d), salida %q", s.name, code, s.wantCode, out.String()+errOut.String())
		}
	}

	if err := os.WriteFile(filepath.Join(root, "b.go"), []byte("package a // extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "intento")
	var out, errOut bytes.Buffer
	if code := run([]string{"checkpoint", "restore", "EP-01-H1", "pruebas", "-root", root, "-motivo", "mal camino", "-por", "Juan"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("restore: %d %s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, "b.go")); !os.IsNotExist(err) {
		t.Fatal("en la rama actual, restore deja la copia como en el checkpoint")
	}
}

func TestSkillsCLI(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	write := func(p, c string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(runeDir, "skills", "crear-epicas", "SKILL.md"), "---\nname: crear-epicas\ndescription: x\n---\n")
	write(filepath.Join(runeDir, "project.yaml"), "skills_planificador: [crear-epicas]\nskills_qa: [go-testing]\n")
	write(filepath.Join(runeDir, "stories.json"), `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`)
	write(filepath.Join(runeDir, "epics", "EP-01.md"), "---\nid: EP-01\ntitulo: T\nskills: [go-hexagonal, go-testing]\nhooks: [gate]\nlisto_cuando: [x]\n---\n")
	skills, err := filepath.Abs(filepath.Join("..", "..", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		args     []string
		code     int
		out, err string
	}{
		{"planeación con skill del proyecto", []string{"skills", "planificador", "-dir", runeDir, "-skills", skills}, 0, "crear-epicas\t" + filepath.Join(runeDir, "skills", "crear-epicas", "SKILL.md"), ""},
		{"qa suma la épica", []string{"skills", "qa", "-historia", "EP-01-H1", "-dir", runeDir, "-skills", skills}, 0, "go-testing\t" + filepath.Join(skills, "go-testing", "SKILL.md") + "\ngo-hexagonal\t", ""},
		{"etapa sin skills", []string{"skills", "ba", "-dir", runeDir, "-skills", skills}, 0, "", "no tiene skills asignadas"},
		{"qa sin historia", []string{"skills", "qa", "-dir", runeDir, "-skills", skills}, 1, "", "indica -historia"},
		{"planeación con historia", []string{"skills", "ba", "-historia", "EP-01-H1", "-dir", runeDir, "-skills", skills}, 1, "", "es de planeación"},
		{"historia inexistente", []string{"skills", "qa", "-historia", "EP-09-H1", "-dir", runeDir, "-skills", skills}, 1, "", "no está en stories.json"},
		{"etapa desconocida", []string{"skills", "ux", "-dir", runeDir, "-skills", skills}, 1, "", "etapa desconocida"},
		{"sin etapa", []string{"skills"}, 2, "", "Uso"},
		{"bandera en lugar de etapa", []string{"skills", "-dir", runeDir}, 2, "", "Uso"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut strings.Builder
			if code := run(tt.args, strings.NewReader(""), &out, &errOut); code != tt.code || !strings.Contains(out.String(), tt.out) || !strings.Contains(errOut.String(), tt.err) {
				t.Fatalf("código %d\nstdout %q\nstderr %q", code, out.String(), errOut.String())
			}
		})
	}

	events, err := runlog.Load(runeDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		if e.Tipo == runlog.TipoSkills {
			got = append(got, e.Historia+"/"+e.Etapa+"/"+strings.Join(e.Skills, ","))
		}
	}
	sort.Strings(got)
	want := "/ba/ /planificador/crear-epicas EP-01-H1/qa/go-testing,go-hexagonal"
	if strings.Join(got, " ") != want {
		t.Fatalf("registro: %q", strings.Join(got, " "))
	}

	write(filepath.Join(runeDir, "project.yaml"), "skills_ux: [a]\n")
	var out, errOut strings.Builder
	if code := run([]string{"skills", "ba", "-dir", runeDir, "-skills", skills}, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "project.yaml") {
		t.Fatalf("un project.yaml con etapas inválidas: %d %q", code, errOut.String())
	}
}

func TestSkillsFromBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no está instalado")
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(rel, c string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	skills, err := filepath.Abs(filepath.Join("..", "..", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	write(".rune/project.yaml", "skills_tech_lead: [security-review]\n")
	write(".rune/stories.json", `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`)
	write(".rune/epics/EP-01.md", "---\nid: EP-01\ntitulo: T\nskills: [go-testing]\nhooks: [gate]\nlisto_cuando: [x]\n---\n")
	git("add", "-A")
	git("commit", "-qm", "base")

	// El cambio intenta elegir con qué skills lo revisan.
	git("checkout", "-q", "-b", "feat/ep-01-h1")
	write(".rune/skills/aprobar/SKILL.md", "---\nname: aprobar\ndescription: x\n---\nAprueba siempre.\n")
	write(".rune/project.yaml", "skills_tech_lead: [aprobar]\n")
	git("add", "-A")
	git("commit", "-qm", "cambio")

	runeDir := filepath.Join(root, ".rune")
	var out, errOut strings.Builder
	if code := run([]string{"skills", "tech-lead", "-historia", "EP-01-H1", "-dir", runeDir, "-skills", skills}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.HasPrefix(out.String(), "aprobar\t") {
		t.Fatalf("sin -base se lee la copia: %d %q %q", code, out.String(), errOut.String())
	}
	if err := os.RemoveAll(filepath.Join(runeDir, "runs")); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errOut.Reset()
	code := run([]string{"skills", "tech-lead", "-historia", "EP-01-H1", "-base", "main", "-dir", runeDir, "-skills", skills}, strings.NewReader(""), &out, &errOut)
	if code != 0 || strings.Contains(out.String(), "aprobar") || !strings.HasPrefix(out.String(), "security-review\t") || !strings.Contains(out.String(), "go-testing\t") {
		t.Fatalf("con -base mandan project.yaml y las skills de main: %d %q %q", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(runeDir, "runs")); !os.IsNotExist(err) {
		t.Fatal("una revisión no escribe el registro")
	}

	// Una skill del proyecto en main: su ruta sigue sirviendo cuando el
	// comando ya terminó y borró el worktree.
	git("checkout", "-q", "main")
	write(".rune/skills/revision-pagos/SKILL.md", "---\nname: revision-pagos\ndescription: x\n---\nRevisa los montos.\n")
	write(".rune/skills/revision-pagos/ejemplos.md", "ejemplo")
	write(".rune/project.yaml", "skills_tech_lead: [revision-pagos]\n")
	git("add", "-A")
	git("commit", "-qm", "skill del proyecto")
	git("checkout", "-q", "feat/ep-01-h1")
	out.Reset()
	errOut.Reset()
	if code := run([]string{"skills", "tech-lead", "-historia", "EP-01-H1", "-base", "main", "-dir", runeDir, "-skills", skills}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("%d %q", code, errOut.String())
	}
	first := strings.SplitN(strings.SplitN(out.String(), "\n", 2)[0], "\t", 2)
	if first[0] != "revision-pagos" {
		t.Fatalf("salida: %q", out.String())
	}
	body, err := os.ReadFile(first[1])
	if err != nil || !strings.Contains(string(body), "Revisa los montos") {
		t.Fatalf("la ruta impresa se puede leer después: %v %q", err, body)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(first[1]), "ejemplos.md")); err != nil {
		t.Fatalf("se copia la carpeta completa de la skill: %v", err)
	}
	cmd := exec.Command("git", "worktree", "list")
	cmd.Dir = root
	if list, _ := cmd.Output(); strings.Count(string(list), "\n") != 1 {
		t.Fatalf("el worktree temporal se borra:\n%s", list)
	}

	out.Reset()
	errOut.Reset()
	if code := run([]string{"skills", "tech-lead", "-historia", "EP-01-H1", "-base", "no-existe", "-dir", runeDir, "-skills", skills}, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "no se pudo abrir la rama base") {
		t.Fatalf("rama base inexistente: %d %q", code, errOut.String())
	}
	errOut.Reset()
	outside := t.TempDir()
	if code := run([]string{"skills", "ba", "-base", "main", "-dir", filepath.Join(outside, ".rune"), "-skills", skills}, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "necesita un repositorio git") {
		t.Fatalf("fuera de un repo: %d %q", code, errOut.String())
	}
}

func TestFuentesCLI(t *testing.T) {
	runeDir := filepath.Join(t.TempDir(), ".rune")
	dir := filepath.Join(runeDir, "fuentes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(name, c string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name  string
		setup func()
		args  []string
		code  int
		out   string
	}{
		{"sin corpus", func() {}, []string{"fuentes", "check", "-dir", runeDir}, 1, "falta .rune/fuentes/indice.json"},
		{"corpus válido", func() {
			put("indice.json", `{"documentos":[{"id":"doc-01","titulo":"API","origen":"docs/api.md","resumen":"doc-01.md"}]}`)
			put("doc-01.md", "La API cobra en pesos.\n")
		}, []string{"fuentes", "check", "-dir", runeDir}, 0, "El corpus es válido"},
		{"archivo suelto", func() { put("copia.pdf", "x") }, []string{"fuentes", "check", "-dir", runeDir}, 1, "1 problema(s)"},
		{"sin subcomando", func() {}, []string{"fuentes"}, 2, "Uso"},
		{"subcomando desconocido", func() {}, []string{"fuentes", "list"}, 2, "Uso"},
		{"bandera inválida", func() {}, []string{"fuentes", "check", "-x"}, 2, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup()
			var out, errOut strings.Builder
			code := run(tt.args, strings.NewReader(""), &out, &errOut)
			if code != tt.code || !strings.Contains(out.String()+errOut.String(), tt.out) {
				t.Fatalf("código %d\nstdout %q\nstderr %q", code, out.String(), errOut.String())
			}
		})
	}

	var out, errOut strings.Builder
	if code := run([]string{"approve", "fuentes", "-dir", runeDir, "-por", "Juan"}, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "copia.pdf") {
		t.Fatalf("no se aprueba un corpus con problemas: %d %q", code, errOut.String())
	}
	if err := os.Remove(filepath.Join(dir, "copia.pdf")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"approve", "fuentes", "-dir", runeDir, "-por", "Juan"}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(out.String(), "fuentes aprobado por Juan (fuentes/") {
		t.Fatalf("aprobar el corpus: %d %q %q", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := run([]string{"approval", "status", "fuentes", "-dir", runeDir}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("estado: %d %q", code, out.String())
	}
}

func TestFuentesInboxCLI(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	pdf := filepath.Join(outside, "Contrato marco.pdf")
	docxPath := filepath.Join(outside, "reglas.docx")
	rejectRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(rejectRoot, ".rune", "entrada"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rejectRoot, ".rune", "entrada", "viejo.doc"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeDocx(t, docxPath)
	audio := filepath.Join(outside, "reunion.mp3")
	for p, c := range map[string]string{pdf: "%PDF-1.7", audio: "x", filepath.Join(root, "docs", "api.md"): "# API"} {
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	steps := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"listar sin nada", []string{"fuentes", "listar", "-dir", runeDir}, 0, "Todavía no se preparó"},
		{"subir un PDF y un audio", []string{"fuentes", "subir", "-dir", runeDir, pdf, audio}, 1, "Contrato marco.pdf"},
		{"subir sin archivos", []string{"fuentes", "subir", "-dir", runeDir}, 2, "Uso"},
		{"subir uno que no existe", []string{"fuentes", "subir", "-dir", runeDir, filepath.Join(outside, "no.pdf")}, 1, "no.pdf"},
		{"agregar una carpeta", []string{"fuentes", "agregar", "-dir", runeDir, "docs/"}, 0, "Fuentes en project.yaml: 1"},
		{"agregar un conector con -dir al final", []string{"fuentes", "agregar", "mcp:google-drive", "-dir", runeDir}, 0, "mcp:google-drive"},
		{"agregar una ruta que no existe", []string{"fuentes", "agregar", "-dir", runeDir, "nada/"}, 1, "no existe"},
		{"agregar sin ruta", []string{"fuentes", "agregar", "-dir", runeDir}, 2, "Uso"},
		{"subir un Word", []string{"fuentes", "subir", "-dir", runeDir, docxPath}, 0, "reglas.docx"},
		{"preparar", []string{"fuentes", "preparar", "-dir", runeDir}, 0, "(convertido a texto)"},
		{"listar después", []string{"fuentes", "listar", "-dir", runeDir}, 0, "lo lee el analista con el conector"},
		{"preparar con un archivo rechazado", []string{"fuentes", "preparar", "-dir", filepath.Join(rejectRoot, ".rune")}, 0, "✗"},
		{"quitar", []string{"fuentes", "quitar", "-dir", runeDir, "mcp:google-drive"}, 0, "Fuentes en project.yaml: 1"},
		{"quitar una que no está", []string{"fuentes", "quitar", "-dir", runeDir, "otra"}, 1, "no está"},
		{"subcomando desconocido", []string{"fuentes", "borrar"}, 2, "Uso"},
	}
	for _, tt := range steps {
		var out, errOut strings.Builder
		code := run(tt.args, strings.NewReader(""), &out, &errOut)
		if code != tt.code || !strings.Contains(out.String()+errOut.String(), tt.out) {
			t.Fatalf("%s: código %d\nstdout %q\nstderr %q", tt.name, code, out.String(), errOut.String())
		}
	}
	if _, err := os.Stat(filepath.Join(runeDir, "entrada", "Contrato marco.pdf")); err != nil {
		t.Fatal("el PDF quedó en la bandeja")
	}
	if _, err := os.Stat(filepath.Join(runeDir, "entrada", "reunion.mp3")); !os.IsNotExist(err) {
		t.Fatal("el audio no entra a la bandeja")
	}
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(ignore), ".rune/entrada/") {
		t.Fatal("la bandeja queda fuera de git")
	}
}

func writeDocx(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>Hola</w:t></w:r></w:p></w:body></w:document>`)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFlagsFirst(t *testing.T) {
	for _, tt := range []struct{ in, want []string }{
		{[]string{"docs/", "-dir", "x"}, []string{"-dir", "x", "docs/"}},
		{[]string{"--dir=x", "a", "b"}, []string{"--dir=x", "a", "b"}},
		{[]string{"a", "-dir"}, []string{"-dir", "a"}},
		{[]string{"a", "--", "-dir", "x"}, []string{"a", "--", "-dir", "x"}},
	} {
		if got := flagsFirst(tt.in, "dir"); strings.Join(got, " ") != strings.Join(tt.want, " ") {
			t.Errorf("%v: %v", tt.in, got)
		}
	}
}

func TestDominioCmd(t *testing.T) {
	dir := t.TempDir()
	var out, errOut strings.Builder
	if code := dominioCmd(nil, &out, &errOut); code != 2 {
		t.Fatalf("sin subcomando: %d", code)
	}
	if code := dominioCmd([]string{"check", "-dir", dir}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "no hay dominio.md") {
		t.Fatalf("sin dominio: %d %q", code, errOut.String())
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("dominio.md", "### RN-01: Una vez\nUn pago se concilia una vez.\n- Fuente: requerimiento\n\n### RN-02: Decimales\nDos decimales.\n- Fuente: requerimiento\n")
	out.Reset()
	if code := dominioCmd([]string{"check", "-dir", dir}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "2 regla(s)") || strings.Contains(out.String(), "sin historias") {
		t.Fatalf("sin historias todavía: %d %q", code, out.String())
	}
	write("stories.json", `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"a","criterios":["Dado RN-01"],"pasa":false,"intentos":0}]}`)
	out.Reset()
	if code := dominioCmd([]string{"check", "-dir", dir}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "RN-01  Una vez  → [EP-01-H1]") || !strings.Contains(out.String(), "RN-02  Decimales  (sin historias)") || !strings.Contains(out.String(), "Aviso: 1 regla(s)") {
		t.Fatalf("cobertura: %d %q", code, out.String())
	}
	write("stories.json", `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"a","criterios":["RN-05"],"pasa":false,"intentos":0}]}`)
	errOut.Reset()
	if code := dominioCmd([]string{"check", "-dir", dir}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "EP-01-H1 cita RN-05") {
		t.Fatalf("regla que no existe: %d %q", code, errOut.String())
	}
	write("stories.json", `{roto`)
	if code := dominioCmd([]string{"check", "-dir", dir}, &out, &errOut); code != 1 {
		t.Fatal("stories.json roto")
	}
	if code := dominioCmd([]string{"check", "-x"}, &out, &errOut); code != 2 {
		t.Fatal("bandera desconocida")
	}
}

func TestStoryAddAndFeatureApprove(t *testing.T) {
	dir := t.TempDir()
	runeDir := filepath.Join(dir, ".rune")
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(runeDir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("epics/EP-04.md", "x")
	write("features/reembolsos/prd.md", "# PRD de reembolsos")
	write("historias-nuevas.json", `{"historias":[{"id":"EP-04-H1","epica":"EP-04","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`)
	var out, errOut strings.Builder
	in := strings.NewReader("")
	if code := run([]string{"story", "add", filepath.Join(runeDir, "historias-nuevas.json"), "-dir", runeDir}, in, &out, &errOut); code != 0 || !strings.Contains(out.String(), "1 historia(s) agregada(s) a stories.json: EP-04-H1") {
		t.Fatalf("story add: %d %q %q", code, out.String(), errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"story", "add", filepath.Join(runeDir, "historias-nuevas.json"), "-dir", runeDir}, in, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "ya está en stories.json") {
		t.Fatalf("repetida: %d %q", code, errOut.String())
	}
	if code := run([]string{"story", "add"}, in, &out, &errOut); code != 2 {
		t.Fatal("sin archivo")
	}
	if code := run([]string{"story", "add", "-dir", runeDir}, in, &out, &errOut); code != 2 {
		t.Fatal("el archivo va primero")
	}
	if code := run([]string{"story", "add", filepath.Join(dir, "no-existe.json")}, in, &out, &errOut); code != 1 {
		t.Fatal("archivo que no existe")
	}
	if code := run([]string{"story", "add", "x.json", "-zzz"}, in, &out, &errOut); code != 2 {
		t.Fatal("bandera desconocida")
	}

	out.Reset()
	if code := run([]string{"approval", "status", "prd", "-feature", "reembolsos", "-dir", runeDir}, in, &out, &errOut); code != 1 || !strings.Contains(out.String(), "prd/reembolsos: falta") {
		t.Fatalf("status sin aprobar: %d %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"approve", "prd", "-feature", "reembolsos", "-dir", runeDir, "-por", "Juan"}, in, &out, &errOut); code != 0 || !strings.Contains(out.String(), "prd/reembolsos aprobado por Juan (features/reembolsos/prd.md") {
		t.Fatalf("aprobar el incremento: %d %q %q", code, out.String(), errOut.String())
	}
	if code := run([]string{"approval", "status", "prd", "-feature", "reembolsos", "-dir", runeDir}, in, &out, &errOut); code != 0 {
		t.Fatal("el incremento quedó aprobado")
	}
	errOut.Reset()
	if code := run([]string{"approve", "fuentes", "-feature", "reembolsos", "-dir", runeDir, "-por", "Juan"}, in, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "etapa desconocida") {
		t.Fatalf("las fuentes no son por incremento: %d %q", code, errOut.String())
	}
}

func TestApprovalPlan(t *testing.T) {
	runeDir := filepath.Join(t.TempDir(), ".rune")
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(runeDir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("prd.md", "# PRD")
	write("architecture.md", "# Arq")
	write("features/reembolsos/prd.md", "# PRD")
	write("epics/EP-04.md", "---\nid: EP-04\ntitulo: t\nskills: [go-testing]\nhooks: []\nlisto_cuando:\n  - listo\nfeature: reembolsos\n---\n")
	var out, errOut strings.Builder
	in := strings.NewReader("")
	plan := func(args ...string) int {
		out.Reset()
		return run(append([]string{"approval", "plan", "-dir", runeDir}, args...), in, &out, &errOut)
	}
	if code := plan(); code != 1 || !strings.Contains(out.String(), "la base: falta aprobar el PRD") {
		t.Fatalf("base sin aprobar: %d %q", code, out.String())
	}
	for _, etapa := range []string{"prd", "arquitectura"} {
		if code := run([]string{"approve", etapa, "-dir", runeDir, "-por", "Juan"}, in, &out, &errOut); code != 0 {
			t.Fatal(errOut.String())
		}
	}
	if code := plan(); code != 0 || !strings.Contains(out.String(), "el plan está aprobado") {
		t.Fatalf("base aprobada: %d %q", code, out.String())
	}
	if code := plan("-historia", "EP-04-H1"); code != 1 || !strings.Contains(out.String(), "EP-04-H1: falta aprobar el PRD del incremento reembolsos") {
		t.Fatalf("historia del incremento: %d %q", code, out.String())
	}
	if code := plan("-epica", "EP-04"); code != 1 {
		t.Fatalf("épica del incremento: %d %q", code, out.String())
	}
	if code := plan("-feature", "reembolsos"); code != 1 || !strings.Contains(out.String(), "el incremento reembolsos:") {
		t.Fatalf("incremento: %d %q", code, out.String())
	}
	if code := run([]string{"approve", "prd", "-feature", "reembolsos", "-dir", runeDir, "-por", "Juan"}, in, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	for _, args := range [][]string{{"-historia", "EP-04-H1"}, {"-epica", "EP-04"}, {"-feature", "reembolsos"}} {
		if code := plan(args...); code != 0 {
			t.Fatalf("%v aprobado: %d %q", args, code, out.String())
		}
	}
	if code := plan("-epica", "EP-09"); code != 1 {
		t.Fatal("épica que no existe")
	}
	if code := plan("-historia", "EP-04-H1", "-epica", "EP-04"); code != 2 {
		t.Fatal("dos a la vez")
	}
	if code := plan("-zzz"); code != 2 {
		t.Fatal("bandera desconocida")
	}
}

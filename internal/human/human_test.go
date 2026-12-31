package human

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

func TestWho(t *testing.T) {
	dir := t.TempDir()
	if _, err := exec.LookPath("git"); err == nil {
		for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Juan Esteban"}} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, out)
			}
		}
		if got := Who(dir); got != "Juan Esteban" {
			t.Fatalf("Who = %q, se esperaba user.name de git", got)
		}
	}
	t.Setenv("USER", "juane")
	t.Setenv("HOME", t.TempDir()) // sin configuración global de git
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := Who(t.TempDir()); got != "juane" {
		t.Fatalf("sin git, Who debe usar el usuario del sistema; llegó %q", got)
	}
}

func TestDecideLogs(t *testing.T) {
	runeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(runeDir, "stories.json"), []byte(`{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Decide(runeDir, "EP-01-H1", spec.DecisionOtroIntento, " faltaba un mock ", "Juan")
	if err != nil || s.Extra != 1 {
		t.Fatalf("%+v %v", s, err)
	}
	events, err := runlog.Load(runeDir)
	if err != nil || len(events) != 1 {
		t.Fatalf("%v %v", events, err)
	}
	e := events[0]
	if e.Tipo != runlog.TipoDecision || e.Decision != spec.DecisionOtroIntento || e.Motivo != "faltaba un mock" || e.Por != "Juan" {
		t.Fatalf("evento %+v", e)
	}
	if _, err := Decide(runeDir, "EP-01-H1", "aprobar", "m", "Juan"); err == nil || !strings.Contains(err.Error(), "desconocida") {
		t.Fatalf("decisión desconocida: %v", err)
	}
}

func TestApprove(t *testing.T) {
	runeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(runeDir, "prd.md"), []byte("# PRD"), 0o644); err != nil {
		t.Fatal(err)
	}
	if a, err := Approve(runeDir, "prd", "Juan", "ok"); err != nil || a.Por != "Juan" {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestApproveSources(t *testing.T) {
	runeDir := filepath.Join(t.TempDir(), ".rune")
	dir := filepath.Join(runeDir, "fuentes")
	put := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("indice.json", `{"documentos":[{"id":"doc-01","titulo":"API","origen":"docs/api.md","resumen":"doc-01.md"}]}`)
	put("doc-01.md", "token de la API: "+"ghp_"+strings.Repeat("a1B2", 9)+"\n")

	errs := CheckCorpus(runeDir)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "doc-01.md parece tener un secreto") {
		t.Fatalf("un secreto en el corpus: %v", errs)
	}
	if _, err := Approve(runeDir, "fuentes", "Juan", ""); err == nil || !strings.Contains(err.Error(), "corrígelos antes de aprobar") {
		t.Fatalf("no se aprueba un corpus con problemas: %v", err)
	}

	put("doc-01.md", "La API cobra en pesos. El original tiene un token que no se copió.\n")
	if errs := CheckCorpus(runeDir); len(errs) != 0 {
		t.Fatal(errs)
	}
	if a, err := Approve(runeDir, "fuentes", "Juan", "revisado"); err != nil || a.Archivo != "fuentes/" {
		t.Fatalf("%+v %v", a, err)
	}
}

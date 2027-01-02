package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgenteAndRun(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plugin, _ := filepath.Abs(filepath.Join("..", ".."))
	var out, errOut strings.Builder

	// Sin project.yaml, todo con claude.
	if code := agenteCmd([]string{"desarrollador", "-dir", runeDir}, &out, &errOut); code != 0 || strings.TrimSpace(out.String()) != "claude" {
		t.Fatalf("sin project.yaml: %d %q %q", code, out.String(), errOut.String())
	}
	write(".rune/project.yaml", "test: go test ./...\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\nagente_desarrollador: codex\nagente_tech_lead: antigravity\nagente_arquitecto: gemini\n")
	out.Reset()
	if code := agenteCmd([]string{"desarrollador", "-dir", runeDir}, &out, &errOut); code != 0 || strings.TrimSpace(out.String()) != "codex" {
		t.Fatalf("agente del desarrollador: %d %q", code, out.String())
	}
	for _, args := range [][]string{nil, {"-dir", runeDir}, {"diseño"}, {"qa", "-x"}} {
		if code := agenteCmd(args, &out, &errOut); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}

	var gotDir string
	var gotArgv, gotEnv []string
	launch := func(dir string, argv, env []string, _, _ io.Writer) (int, error) {
		gotDir, gotArgv, gotEnv = dir, argv, env
		return 3, nil
	}
	run := func(args ...string) int {
		errOut.Reset()
		return agentRun(append(args, "-dir", runeDir, "-plugin", plugin), &out, &errOut, launch)
	}

	// Sin los hooks de Codex, no corre: sería un agente sin barreras.
	if code := run("desarrollador", "-tarea", "Implementa EP-01-H1", "-historia", "EP-01-H1"); code != 1 || !strings.Contains(errOut.String(), "faltan los hooks de Runeforge para codex en .codex/hooks.json") {
		t.Fatalf("sin hooks: %d %q", code, errOut.String())
	}
	write(".rune/stories.json", `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`)
	write(".rune/epics/EP-01.md", "---\nid: EP-01\ntitulo: t\nskills: [go-testing]\nhooks: []\nlisto_cuando:\n  - listo\n---\n")
	write(".codex/hooks.json", `{"hooks":{"PreToolUse":[{"matcher":"^Bash$","hooks":[{"type":"command","command":"rune hook guard-bash -formato codex"}]}]}}`)
	if code := run("desarrollador", "-tarea", "Implementa EP-01-H1", "-historia", "EP-01-H1"); code != 3 {
		t.Fatalf("con hooks devuelve el código del agente: %d %q", code, errOut.String())
	}
	if gotDir != root || len(gotArgv) != 4 || gotArgv[0] != "codex" || gotArgv[1] != "exec" || gotArgv[2] != "--full-auto" {
		t.Fatalf("comando: %s %v", gotDir, gotArgv)
	}
	prompt := gotArgv[3]
	for _, want := range []string{"rol desarrollador de Runeforge", "## Skills", "- go-testing: ", "## Historia\nEP-01-H1", "## Tarea\nImplementa EP-01-H1"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("falta %q en el prompt", want)
		}
	}
	if strings.HasPrefix(prompt, "---") || strings.Contains(prompt, "\ntools:") {
		t.Error("el prompt no lleva el encabezado de Claude Code")
	}
	if strings.Join(gotEnv, " ") != "RUNE_ROL=desarrollador RUNE_HISTORIA=EP-01-H1" {
		t.Fatalf("entorno: %v", gotEnv)
	}
	if log, err := os.ReadFile(filepath.Join(runeDir, "runs", "EP-01-H1.jsonl")); err != nil || !strings.Contains(string(log), `"tipo":"agente"`) || !strings.Contains(string(log), `"agente":"codex"`) {
		t.Fatalf("registro: %v %s", err, log)
	}

	// Claude trae sus hooks con el plugin; la tarea puede venir de un archivo.
	write("tarea.md", "Escribe el contexto")
	if code := run("analista", "-tarea-archivo", filepath.Join(root, "tarea.md")); code != 3 || gotArgv[0] != "claude" || gotArgv[1] != "-p" || !strings.Contains(gotArgv[2], "## Tarea\nEscribe el contexto") || gotArgv[4] != "acceptEdits" {
		t.Fatalf("claude: %d %v %q", code, gotArgv, errOut.String())
	}
	if strings.Join(gotEnv, " ") != "RUNE_ROL=analista" {
		t.Fatalf("sin historia: %v", gotEnv)
	}
	if code := run("arquitecto", "-tarea", "x"); code != 1 || !strings.Contains(errOut.String(), ".gemini/settings.json") {
		t.Fatalf("gemini sin hooks: %d %q", code, errOut.String())
	}
	write(".gemini/settings.json", `{"hooks":{"BeforeTool":[{"hooks":[{"command":"rune hook guard-bash -formato gemini"}]}]}}`)
	if code := run("arquitecto", "-tarea", "x"); code != 3 || gotArgv[0] != "gemini" || gotArgv[3] != "--approval-mode" {
		t.Fatalf("gemini: %d %v", code, gotArgv)
	}
	if code := run("tech-lead", "-tarea", "x"); code != 1 || !strings.Contains(errOut.String(), "todavía no hay adaptador para antigravity") {
		t.Fatalf("antigravity: %d %q", code, errOut.String())
	}

	for _, args := range [][]string{
		{},
		{"-tarea", "x"},
		{"diseño", "-tarea", "x"},
		{"qa"},
		{"qa", "-zzz"},
	} {
		if code := agentRun(append(args, "-dir", runeDir, "-plugin", plugin), &out, &errOut, launch); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
	if code := run("qa", "-tarea", "x", "-historia", "mal"); code != 1 {
		t.Error("historia inválida")
	}
	if code := run("qa", "-tarea-archivo", filepath.Join(root, "no.md")); code != 1 {
		t.Error("tarea que no existe")
	}
	if code := agentRun([]string{"qa", "-tarea", "x", "-dir", runeDir, "-plugin", t.TempDir()}, &out, &errOut, launch); code != 1 || !strings.Contains(errOut.String(), "no encontré el rol qa") {
		t.Fatalf("sin el plugin: %q", errOut.String())
	}
	write(".rune/project.yaml", "roto: [")
	if code := run("qa", "-tarea", "x"); code != 1 || !strings.Contains(errOut.String(), "project.yaml") {
		t.Fatalf("project.yaml roto: %q", errOut.String())
	}
}

func TestExecAgent(t *testing.T) {
	var out strings.Builder
	if code, err := execAgent(t.TempDir(), []string{"sh", "-c", `echo "$RUNE_ROL"; exit 4`}, []string{"RUNE_ROL=qa"}, &out, io.Discard); err != nil || code != 4 || strings.TrimSpace(out.String()) != "qa" {
		t.Fatalf("%d %v %q", code, err, out.String())
	}
	if _, err := execAgent(t.TempDir(), []string{"no-existe-este-agente"}, nil, io.Discard, io.Discard); err == nil {
		t.Fatal("un agente que no está instalado")
	}
}

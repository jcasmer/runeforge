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
	write(".codex/hooks.json", codexHooks)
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
	write(".gemini/settings.json", geminiHooks)
	if code := run("arquitecto", "-tarea", "x"); code != 3 || gotArgv[0] != "gemini" || gotArgv[3] != "--approval-mode" {
		t.Fatalf("gemini: %d %v", code, gotArgv)
	}
	if code := run("tech-lead", "-tarea", "x"); code != 1 || !strings.Contains(errOut.String(), "faltan los hooks de Runeforge para antigravity en .agents/hooks.json") {
		t.Fatalf("antigravity sin hooks: %d %q", code, errOut.String())
	}
	if err := initAgent(root, "antigravity", io.Discard); err != nil {
		t.Fatal(err)
	}
	if code := run("tech-lead", "-tarea", "x", "-historia", "EP-01-H1"); code != 3 || strings.Join(gotArgv[3:], " ") != "--mode plan --no-server" || gotArgv[0] != "agy" {
		t.Fatalf("antigravity: %d %v %q", code, gotArgv, errOut.String())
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

const (
	codexHooks = `{"hooks":{
  "PreToolUse":[{"matcher":"^Bash$","hooks":[{"type":"command","command":"rune hook guard-bash -formato codex"}]},
                {"matcher":"^apply_patch$","hooks":[{"type":"command","command":"rune hook guard-edit -formato codex"}]}],
  "Stop":[{"hooks":[{"type":"command","command":"rune hook gate -formato codex"}]}]}}`
	geminiHooks = `{"hooks":{
  "BeforeTool":[{"hooks":[{"type":"command","command":"rune hook guard-bash -formato gemini"},{"type":"command","command":"E:\\bin\\rune.exe hook guard-edit -formato gemini"}]}],
  "AfterAgent":[{"hooks":[{"type":"command","command":"/usr/local/bin/rune hook gate -formato gemini"}]}]}}`
)

func TestHooksInstalled(t *testing.T) {
	cases := []struct {
		name, agente, file, content, want string
	}{
		{"codex completo", "codex", ".codex/hooks.json", codexHooks, ""},
		{"gemini completo, rune por su ruta", "gemini", ".gemini/settings.json", geminiHooks, ""},
		{"claude trae los hooks con el plugin", "claude", "", "", ""},
		{"sin archivo", "codex", "", "", "no se pudo leer"},
		{"JSON inválido", "codex", ".codex/hooks.json", `{"hooks":`, "el JSON no es válido"},
		{"solo guard-bash", "codex", ".codex/hooks.json", `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"rune hook guard-bash -formato codex"}]}]}}`, "guard-edit en PreToolUse"},
		{"sin gate", "gemini", ".gemini/settings.json", `{"hooks":{"BeforeTool":[{"hooks":[{"command":"rune hook guard-bash -formato gemini"},{"command":"rune hook guard-edit -formato gemini"}]}]}}`, "gate en AfterAgent"},
		{"el texto en un comentario no cuenta", "codex", ".codex/hooks.json", `{"nota":"rune hook guard-bash -formato codex rune hook guard-edit -formato codex rune hook gate -formato codex"}`, "guard-bash en PreToolUse"},
		{"un hook desactivado no cuenta", "codex", ".codex/hooks.json", strings.Replace(codexHooks, `"type":"command","command":"rune hook gate`, `"type":"command","enabled":false,"command":"rune hook gate`, 1), "gate en Stop"},
		{"gate en el evento equivocado", "codex", ".codex/hooks.json", strings.Replace(codexHooks, `"Stop"`, `"SessionStart"`, 1), "gate en Stop"},
		{"formato de otro agente", "gemini", ".gemini/settings.json", strings.ReplaceAll(geminiHooks, "-formato gemini", "-formato codex"), "guard-bash en BeforeTool"},
		{"otro comando con el mismo texto", "codex", ".codex/hooks.json", strings.Replace(codexHooks, "rune hook guard-edit -formato codex", "echo rune hook guard-edit -formato codex", 1), "guard-edit en PreToolUse"},
		{"agente sin adaptador", "cursor", "", "", "todavía no hay adaptador"},
		{"matcher que no alcanza a apply_patch", "codex", ".codex/hooks.json", strings.Replace(codexHooks, "^apply_patch$", "^Bash$", 1), "guard-edit en PreToolUse para apply_patch"},
		{"matcher que no alcanza a replace", "gemini", ".gemini/settings.json", `{"hooks":{
  "BeforeTool":[{"matcher":"run_shell_command","hooks":[{"command":"rune hook guard-bash -formato gemini"}]},
                {"matcher":"^write_file$","hooks":[{"command":"rune hook guard-edit -formato gemini"}]}],
  "AfterAgent":[{"hooks":[{"command":"rune hook gate -formato gemini"}]}]}}`, "guard-edit en BeforeTool para replace"},
		{"matcher inválido no cuenta", "codex", ".codex/hooks.json", strings.Replace(codexHooks, "^Bash$", "(", 1), "guard-bash en PreToolUse para Bash"},
		{"matcher sin anclar no cuenta como cubierto", "antigravity", ".agents/hooks.json", strings.Replace(antigravityHooks, `"matcher": "*",
        "hooks": [
          { "type": "command", "command": "rune hook guard-bash`, `"matcher": "command",
        "hooks": [
          { "type": "command", "command": "rune hook guard-bash`, 1), "guard-bash en PreToolUse para run_command"},
		{"antigravity de rune init", "antigravity", ".agents/hooks.json", antigravityHooks, ""},
		{"antigravity con otro grupo y matcher por herramienta", "antigravity", ".agents/hooks.json", `{
  "otro": {"Stop": [{"type": "command", "command": "echo fin"}]},
  "rf": {
    "PreToolUse": [
      {"matcher": "^run_command$", "hooks": [{"type": "command", "command": "rune hook guard-bash -formato antigravity"}]},
      {"matcher": "^(write_file|edit_file)$", "hooks": [{"type": "command", "command": "rune hook guard-edit -formato antigravity"}]}
    ],
    "Stop": [{"type": "command", "command": "rune hook gate -formato antigravity", "timeout": 600}]
  }
}`, ""},
		{"antigravity con el grupo apagado", "antigravity", ".agents/hooks.json", strings.Replace(antigravityHooks, `"enabled": true`, `"enabled": false`, 1), "guard-bash en PreToolUse"},
		{"antigravity con gate en un grupo", "antigravity", ".agents/hooks.json", strings.Replace(antigravityHooks, `"Stop": [
      { "type": "command", "command": "rune hook gate -formato antigravity", "timeout": 1800 }
    ]`, `"Stop": [{"matcher": "*", "hooks": [{ "type": "command", "command": "rune hook gate -formato antigravity" }]}]`, 1), ""},
		{"antigravity sin gate", "antigravity", ".agents/hooks.json", strings.Replace(antigravityHooks, "rune hook gate -formato antigravity", "echo gate", 1), "gate en Stop"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if c.file != "" {
				mustWriteTestFile(t, filepath.Join(root, filepath.FromSlash(c.file)), c.content)
			}
			err := hooksInstalled(root, c.agente)
			if c.want == "" {
				if err != nil {
					t.Fatalf("no debía fallar: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, esperaba %q", err, c.want)
			}
		})
	}
}

func mustWriteTestFile(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAgentCommand revisa que cada agente reciba el límite de escritura del
// rol: fuera de los guardias, es la primera barrera.
func TestAgentCommand(t *testing.T) {
	cases := []struct {
		agente, etapa, want string
	}{
		{"claude", "desarrollador", "claude -p P --permission-mode acceptEdits"},
		{"claude", "tech-lead", "claude -p P --permission-mode acceptEdits --disallowedTools Edit,Write,NotebookEdit"},
		{"claude", "arquitecto", "claude -p P --permission-mode acceptEdits --disallowedTools Edit,NotebookEdit,Bash"},
		{"codex", "tech-lead", "codex exec --sandbox read-only P"},
		{"codex", "qa", "codex exec --full-auto P"},
		{"gemini", "tech-lead", "gemini -p P --approval-mode auto_edit"},
	}
	for _, c := range cases {
		argv, err := agentCommand(c.agente, c.etapa, "P")
		if err != nil || strings.Join(argv, " ") != c.want {
			t.Errorf("%s %s: %v %v", c.agente, c.etapa, argv, err)
		}
	}
	for etapa, want := range map[string]string{
		"tech-lead":     "agy -p P --mode plan --no-server",
		"desarrollador": "agy -p P --mode accept-edits --no-server",
	} {
		if argv, err := agentCommand("antigravity", etapa, "P"); err != nil || strings.Join(argv, " ") != want {
			t.Errorf("antigravity %s: %v %v", etapa, argv, err)
		}
	}
	if _, err := agentCommand("cursor", "qa", "P"); err == nil {
		t.Error("cursor no tiene adaptador")
	}
}

func TestInitAgent(t *testing.T) {
	root := t.TempDir()
	var out strings.Builder
	if err := initAgent(root, "antigravity", &out); err != nil || !strings.Contains(out.String(), "creado") {
		t.Fatalf("crear: %v %q", err, out.String())
	}
	if err := hooksInstalled(root, "antigravity"); err != nil {
		t.Fatalf("lo que escribe init tiene que pasar la comprobación de rune run: %v", err)
	}
	// Un archivo que ya existe no se toca, y se avisa lo que le falta.
	file := filepath.Join(root, ".agents", "hooks.json")
	mustWriteTestFile(t, file, `{"mio": {"Stop": [{"type": "command", "command": "echo fin"}]}}`)
	out.Reset()
	if err := initAgent(root, "antigravity", &out); err != nil || !strings.Contains(out.String(), "ya existe") || !strings.Contains(out.String(), "Aviso: faltan los hooks") {
		t.Fatalf("existente: %v %q", err, out.String())
	}
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "mio") || strings.Contains(string(data), "runeforge") {
		t.Fatalf("no debía tocar el archivo: %s", data)
	}
	out.Reset()
	if err := initAgent(root, "claude", &out); err != nil || !strings.Contains(out.String(), "plugin") {
		t.Fatalf("claude: %v %q", err, out.String())
	}
	if err := initAgent(root, "codex", &out); err == nil || !strings.Contains(err.Error(), "todavía no escribe") {
		t.Fatalf("codex: %v", err)
	}
	if err := initAgent(root, "cursor", &out); err == nil || !strings.Contains(err.Error(), "agente desconocido") {
		t.Fatalf("cursor: %v", err)
	}
}

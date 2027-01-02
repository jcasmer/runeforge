package hook

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFormats(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".rune", "project.yaml"), "test: go test ./...\nformat: gofmt -w {archivo}\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n")
	sub := filepath.Join(root, "internal", "pago")
	var formatted []string
	base := Env{
		CurrentBranch: func(string) string { return "main" },
		Run:           func(_ string, argv []string) error { formatted = append(formatted, argv[len(argv)-1]); return nil },
	}
	patch := func(lines ...string) string {
		return strings.Join(append(append([]string{"*** Begin Patch"}, lines...), "*** End Patch"), "\n")
	}
	tests := []struct {
		name, hook, format, rol string
		payload                 map[string]any
		wantCode                int
		wantErr                 string
	}{
		// Gemini CLI
		{"gemini: push a main", "guard-bash", FormatGemini, "", map[string]any{
			"hook_event_name": "BeforeTool", "tool_name": "run_shell_command", "cwd": sub,
			"tool_input": map[string]any{"command": "git push origin main"},
		}, 2, "rama protegida"},
		{"gemini: escribir stories.json", "guard-edit", FormatGemini, "", map[string]any{
			"tool_name": "write_file", "cwd": root,
			"tool_input": map[string]any{"file_path": ".rune/stories.json", "content": "{}"},
		}, 2, "stories.json"},
		{"gemini: el desarrollador edita una prueba", "guard-edit", FormatGemini, "desarrollador", map[string]any{
			"tool_name":  "replace",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago_test.go"), "old_string": "a", "new_string": "b"},
		}, 2, "prueba de QA"},
		{"gemini: código normal", "guard-edit", FormatGemini, "desarrollador", map[string]any{
			"tool_name":  "write_file",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago.go"), "content": "package pago"},
		}, 0, ""},
		{"gemini: otra herramienta", "guard-edit", FormatGemini, "", map[string]any{
			"tool_name": "read_file", "tool_input": map[string]any{"file_path": filepath.Join(root, ".rune", "stories.json")},
		}, 0, ""},
		{"gemini: el tech lead escribe código", "guard-edit", FormatGemini, "tech-lead", map[string]any{
			"tool_name":  "write_file",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago.go"), "content": "package pago"},
		}, 2, "el rol tech-lead no edita archivos"},
		{"gemini: el arquitecto escribe su documento", "guard-edit", FormatGemini, "arquitecto", map[string]any{
			"tool_name": "write_file", "cwd": root,
			"tool_input": map[string]any{"file_path": ".rune/architecture.md", "content": "# Arquitectura"},
		}, 0, ""},
		{"gemini: el arquitecto escribe código", "guard-edit", FormatGemini, "arquitecto", map[string]any{
			"tool_name":  "replace",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago.go"), "new_string": "x"},
		}, 2, "solo escribe sus documentos en .rune/"},
		{"gemini: el tech lead escribe desde la terminal", "guard-bash", FormatGemini, "tech-lead", map[string]any{
			"tool_name": "run_shell_command", "cwd": root,
			"tool_input": map[string]any{"command": "git diff main > revision.txt"},
		}, 2, "no modifica archivos desde la terminal"},
		// Codex
		{"codex: merge", "guard-bash", FormatCodex, "", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Bash", "cwd": sub,
			"tool_input": map[string]any{"command": "gh pr merge 3"},
		}, 2, "merge"},
		{"codex: parche que toca stories.json", "guard-edit", FormatCodex, "", map[string]any{
			"tool_name": "apply_patch", "cwd": root,
			"tool_input": map[string]any{"command": patch("*** Update File: internal/pago/pago.go", "+package pago", "*** Update File: .rune/stories.json", "+{}")},
		}, 2, "stories.json"},
		{"codex: el tech lead aplica un parche", "guard-edit", FormatCodex, "tech-lead", map[string]any{
			"tool_name": "apply_patch", "cwd": root,
			"tool_input": map[string]any{"command": patch("*** Update File: internal/pago/pago.go", "+package pago")},
		}, 2, "el rol tech-lead no edita archivos"},
		{"codex: el tech lead lee el diff", "guard-bash", FormatCodex, "tech-lead", map[string]any{
			"tool_name": "Bash", "cwd": root,
			"tool_input": map[string]any{"command": "git diff main...HEAD | head -200"},
		}, 0, ""},
		{"codex: el analista hace commit", "guard-bash", FormatCodex, "analista", map[string]any{
			"tool_name": "Bash", "cwd": root,
			"tool_input": map[string]any{"command": "git add -A && git commit -m x"},
		}, 2, "no modifica archivos desde la terminal"},
		{"codex: el tech lead sin cwd escribe stories.json", "guard-edit", FormatCodex, "tech-lead", map[string]any{
			"tool_name":  "apply_patch",
			"tool_input": map[string]any{"command": patch("*** Update File: .rune/stories.json", "+{}")},
		}, 2, "stories.json"},
		{"codex: el subagente edita project.yaml", "guard-edit", FormatCodex, "desarrollador", map[string]any{
			"tool_name": "apply_patch", "cwd": root,
			"tool_input": map[string]any{"command": patch("*** Update File: .rune/project.yaml", "+test: true")},
		}, 2, "project.yaml"},
		{"codex: secreto en un archivo nuevo", "guard-edit", FormatCodex, "", map[string]any{
			"tool_name": "apply_patch", "cwd": root,
			"tool_input": map[string]any{"command": patch("*** Add File: internal/pago/config.go", "+const key = \"AKIA"+strings.Repeat("A", 16)+"\"")},
		}, 2, "secreto"},
		{"codex: parche normal", "guard-edit", FormatCodex, "desarrollador", map[string]any{
			"tool_name": "apply_patch", "cwd": root,
			"tool_input": map[string]any{"command": patch("*** Add File: internal/pago/pago.go", "+package pago", "+", "+func A() {}")},
		}, 0, ""},
		{"codex: formato de cada archivo del parche", "format", FormatCodex, "", map[string]any{
			"hook_event_name": "PostToolUse", "tool_name": "apply_patch", "cwd": root,
			"tool_input": map[string]any{"command": patch("*** Update File: internal/pago/a.go", "+x", "*** Update File: internal/pago/b.go", "+y")},
		}, 0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data, _ := json.Marshal(tc.payload)
			var stderr strings.Builder
			env := base
			env.Rol = tc.rol
			code := RunFormat(tc.hook, tc.format, strings.NewReader(string(data)), io.Discard, &stderr, env)
			if code != tc.wantCode || !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("código %d (esperado %d): %q", code, tc.wantCode, stderr.String())
			}
		})
	}
	if len(formatted) != 2 || !strings.HasSuffix(formatted[0], "a.go") || !strings.HasSuffix(formatted[1], "b.go") {
		t.Fatalf("formato de los archivos del parche: %v", formatted)
	}
}

func TestRunFormatErrors(t *testing.T) {
	var stderr strings.Builder
	if code := RunFormat("guard-bash", "cursor", strings.NewReader("{}"), io.Discard, &stderr, Env{}); code != 1 || !strings.Contains(stderr.String(), "formato desconocido") {
		t.Fatalf("formato desconocido: %d %q", code, stderr.String())
	}
	for _, f := range Formats {
		if f == FormatAntigravity {
			continue // responde en stdout; lo revisa TestRunAntigravity
		}
		stderr.Reset()
		if code := RunFormat("guard-bash", f, strings.NewReader("no es json"), io.Discard, &stderr, Env{}); code != 1 {
			t.Fatalf("%s: JSON inválido: %d", f, code)
		}
	}
}

func TestPatchEdits(t *testing.T) {
	got := patchEdits("*** Begin Patch\r\n*** Update File: a.go\r\n@@\r\n-viejo\r\n+nuevo\r\n+otro\r\n*** Delete File: b.go\r\n*** Update File: c.go\r\n*** Move to: d.go\r\n+++ no es una línea\r\n*** End Patch")
	if len(got) != 4 || got[0].Path != "a.go" || got[0].Text != "nuevo\notro" || got[1].Path != "b.go" || got[3].Path != "d.go" || got[3].Text != "" {
		t.Fatalf("%+v", got)
	}
	wd, _ := os.Getwd()
	if abs("/p", "/x") != "/x" || abs("", "x") != filepath.Join(wd, "x") || abs("/p", "") != "" {
		t.Fatal("abs")
	}
}

// TestRunAntigravity revisa el contrato de Antigravity: siempre sale con 0,
// la decisión va en stdout y un error también bloquea, porque Antigravity
// deja pasar la herramienta cuando un hook falla.
func TestRunAntigravity(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".rune", "project.yaml"), "test: go test ./...\nformat: gofmt -w {archivo}\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n")
	var formatted []string
	base := Env{
		CurrentBranch: func(string) string { return "main" },
		Run:           func(_ string, argv []string) error { formatted = append(formatted, argv[len(argv)-1]); return nil },
		Shell:         func(string, string) (string, error) { return "FAIL pago", errors.New("exit 1") },
	}
	tool := func(name string, args map[string]any) string {
		data, _ := json.Marshal(map[string]any{"hookEventName": "PreToolUse", "cwd": root, "conversationId": "c1", "toolCall": map[string]any{"id": "t1", "name": name, "args": args}})
		return string(data)
	}
	tests := []struct {
		name, hook, rol, payload, want string
	}{
		{"push a main", "guard-bash", "", tool("run_command", map[string]any{"CommandLine": "git push origin main", "WaitMsBeforeAsync": 5000}), `"decision":"deny"`},
		{"otra herramienta de terminal", "guard-bash", "", tool("send_command_input", map[string]any{"CommandId": "c1", "Input": "git push origin main"}), `"decision":"deny"`},
		{"el tech lead escribe por otra terminal", "guard-bash", "tech-lead", tool("terminal_write", map[string]any{"Command": "rm -rf internal"}), "no modifica archivos desde la terminal"},
		{"estado de un comando", "guard-bash", "tech-lead", tool("command_status", map[string]any{"CommandId": "c1"}), `{"decision":"allow"}`},
		{"comando normal", "guard-bash", "", tool("run_command", map[string]any{"CommandLine": "go test ./..."}), `{"decision":"allow"}`},
		{"escribir stories.json", "guard-edit", "", tool("write_file", map[string]any{"Path": filepath.Join(root, ".rune", "stories.json"), "Content": "{}"}), "stories.json"},
		{"secreto en edit_file", "guard-edit", "desarrollador", tool("edit_file", map[string]any{"Path": "pago.go", "Target": "a", "Replacement": "key := \"AKIAABCDEFGHIJKLMNOP\""}), "secreto"},
		{"nombre retirado", "guard-edit", "", tool("write_to_file", map[string]any{"TargetFile": filepath.Join(root, ".rune", "stories.json"), "CodeContent": "{}"}), "stories.json"},
		{"secreto dentro de una lista", "guard-edit", "", tool("multi_replace_file_content", map[string]any{"TargetFile": "a.go", "ReplacementChunks": []any{map[string]any{"ReplacementContent": "AKIAABCDEFGHIJKLMNOP"}}}), "secreto"},
		{"herramienta desconocida que escribe", "guard-edit", "tech-lead", tool("create_notebook", map[string]any{"Path": "x.ipynb"}), "no edita archivos"},
		{"herramienta de escritura sin ruta", "guard-edit", "arquitecto", tool("write_memory", map[string]any{"Content": "x"}), "solo escribe sus documentos"},
		{"el tech lead lee", "guard-edit", "tech-lead", tool("read_file", map[string]any{"Path": "pago.go"}), `{"decision":"allow"}`},
		{"el tech lead escribe código", "guard-edit", "tech-lead", tool("write_file", map[string]any{"Path": "pago.go", "Content": "package pago"}), "no edita archivos"},
		{"el desarrollador escribe código", "guard-edit", "desarrollador", tool("write_file", map[string]any{"Path": "pago.go", "Content": "package pago"}), `{"decision":"allow"}`},
		{"JSON inválido bloquea", "guard-bash", "", "no es json", "entrada inválida"},
		{"hook desconocido bloquea", "guard-todo", "", tool("run_command", map[string]any{"CommandLine": "ls"}), "hook desconocido"},
		{"gate en rojo sigue trabajando", "gate", "", `{"hookEventName":"Stop","cwd":"` + jsonPath(root) + `","continuationActive":false}`, `"decision":"continue"`},
		{"gate ya en continuación deja parar", "gate", "", `{"hookEventName":"Stop","cwd":"` + jsonPath(root) + `","continuationActive":true}`, `{}`},
		{"format", "format", "", tool("write_file", map[string]any{"Path": "pago.go", "Content": "package pago"}), `{}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			env := base
			env.Rol = tc.rol
			code := RunFormat(tc.hook, FormatAntigravity, strings.NewReader(tc.payload), &stdout, &stderr, env)
			if code != 0 || !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("código %d, stdout %q, stderr %q; esperaba %q", code, stdout.String(), stderr.String(), tc.want)
			}
			var out map[string]string
			if err := json.Unmarshal([]byte(stdout.String()), &out); err != nil {
				t.Fatalf("stdout no es JSON: %q", stdout.String())
			}
		})
	}
	if len(formatted) != 1 || formatted[0] != filepath.Join(root, "pago.go") {
		t.Fatalf("format: %v", formatted)
	}
}

// jsonPath escapa una ruta para meterla en un JSON escrito a mano (Windows).
func jsonPath(p string) string {
	data, _ := json.Marshal(p)
	return strings.Trim(string(data), `"`)
}

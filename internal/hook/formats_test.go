package hook

import (
	"encoding/json"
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
			code := RunFormat(tc.hook, tc.format, strings.NewReader(string(data)), &stderr, env)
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
	if code := RunFormat("guard-bash", "cursor", strings.NewReader("{}"), &stderr, Env{}); code != 1 || !strings.Contains(stderr.String(), "formato desconocido") {
		t.Fatalf("formato desconocido: %d %q", code, stderr.String())
	}
	for _, f := range Formats {
		stderr.Reset()
		if code := RunFormat("guard-bash", f, strings.NewReader("no es json"), &stderr, Env{}); code != 1 {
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

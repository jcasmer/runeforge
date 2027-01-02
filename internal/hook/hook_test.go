package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestRun prueba el recorrido completo con el JSON que envía Claude Code:
// busca project.yaml subiendo carpetas y responde con el código de salida.
func TestRun(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".rune", "project.yaml"), "test: go test ./...\nformat: gofmt -w {archivo}\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main, develop]\n")
	sub := filepath.Join(root, "internal", "pago")

	var formatted []string
	env := Env{
		CurrentBranch: func(string) string { return "develop" },
		Run: func(_ string, argv []string) error {
			formatted = argv
			return nil
		},
		Shell: func(_, command string) (string, error) {
			if command == "go test ./..." {
				return "FAIL pago", errors.New("exit status 1")
			}
			return "", nil
		},
	}

	tests := []struct {
		name     string
		hook     string
		payload  map[string]any
		wantCode int
		wantErr  string
	}{
		{"push a rama protegida del proyecto", "guard-bash", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Bash", "cwd": sub,
			"tool_input": map[string]any{"command": "git push"},
		}, 2, "develop es una rama protegida"},
		{"desarrollador edita prueba", "guard-edit", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Edit", "agent_type": "rune:desarrollador",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago_test.go"), "old_string": "a", "new_string": "b"},
		}, 2, "prueba de QA"},
		{"desarrollador edita código", "guard-edit", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Write", "agent_type": "rune:desarrollador",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago.go"), "content": "package pago"},
		}, 0, ""},
		{"edición sin ruta no bloquea por error", "guard-edit", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Write",
			"tool_input": map[string]any{"content": "package pago"},
		}, 0, ""},
		{"edición sin ruta con un secreto", "guard-edit", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Write",
			"tool_input": map[string]any{"content": "key := \"AKIAABCDEFGHIJKLMNOP\""},
		}, 2, "secreto"},
		{"format tras editar", "format", map[string]any{
			"hook_event_name": "PostToolUse", "tool_name": "Edit",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "pago.go")},
		}, 0, ""},
		{"secreto en Write", "guard-edit", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "Write",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "config.go"), "content": "k := \"AKIA" + "Q3EXAMPLE7ZZTOPX\""},
		}, 2, "secreto"},
		{"secreto en MultiEdit", "guard-edit", map[string]any{
			"hook_event_name": "PreToolUse", "tool_name": "MultiEdit",
			"tool_input": map[string]any{"file_path": filepath.Join(sub, "config.go"), "edits": []map[string]any{{"old_string": "a", "new_string": "AKIA" + "Q3EXAMPLE7ZZTOPX"}}},
		}, 2, "secreto"},
		{"gate con pruebas en rojo", "gate", map[string]any{
			"hook_event_name": "SubagentStop", "agent_type": "rune:desarrollador", "cwd": root, "stop_hook_active": false,
		}, 2, "FAIL pago"},
		{"gate en reintento", "gate", map[string]any{
			"hook_event_name": "SubagentStop", "agent_type": "rune:desarrollador", "cwd": root, "stop_hook_active": true,
		}, 0, ""},
		{"hook desconocido", "deploy", map[string]any{}, 1, "hook desconocido"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, _ := json.Marshal(tt.payload)
			var stderr bytes.Buffer
			code := Run(tt.hook, bytes.NewReader(data), &stderr, env)
			if code != tt.wantCode {
				t.Fatalf("código %d, se esperaba %d; stderr: %s", code, tt.wantCode, stderr.String())
			}
			if tt.wantErr != "" && !strings.Contains(stderr.String(), tt.wantErr) {
				t.Fatalf("stderr %q no contiene %q", stderr.String(), tt.wantErr)
			}
		})
	}

	if want := "gofmt -w " + filepath.Join(sub, "pago.go"); strings.Join(formatted, " ") != want {
		t.Fatalf("format ejecutó %q, se esperaba %q", strings.Join(formatted, " "), want)
	}
}

func TestRunInvalidInput(t *testing.T) {
	var stderr bytes.Buffer
	if code := Run("guard-bash", strings.NewReader("no es json"), &stderr, Env{}); code != 1 {
		t.Fatalf("una entrada inválida debe ser un error que no bloquea (1), llegó %d", code)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunNoPush(t *testing.T) {
	payload := `{"hook_event_name":"PreToolUse","tool_name":"Bash","cwd":"` + t.TempDir() + `","tool_input":{"command":"git push origin feat/ep-01-h1"}}`
	env := Env{CurrentBranch: func(string) string { return "feat/ep-01-h1" }, NoPush: true}
	var stderr bytes.Buffer
	if code := Run("guard-bash", strings.NewReader(payload), &stderr, env); code != 2 {
		t.Fatalf("con NoPush, git push debe bloquearse (2), llegó %d: %s", code, stderr.String())
	}
	env.NoPush = false
	stderr.Reset()
	if code := Run("guard-bash", strings.NewReader(payload), &stderr, env); code != 0 {
		t.Fatalf("sin NoPush, el push a una rama de trabajo pasa, llegó %d: %s", code, stderr.String())
	}
}

// TestRunRecordsBlocks revisa que un bloqueo quede en el registro de la
// historia de la rama actual, sin cambiar la decisión del hook.
func TestRunRecordsBlocks(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".rune", "project.yaml"), "test: go test ./...\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n")
	env := Env{
		CurrentBranch: func(string) string { return "feat/ep-02-h1" },
		Shell:         func(string, string) (string, error) { return "FAIL", errors.New("exit status 1") },
	}
	payloads := []struct {
		hook    string
		payload map[string]any
	}{
		{"guard-bash", map[string]any{"tool_name": "Bash", "cwd": root, "tool_input": map[string]any{"command": "git push origin main"}}},
		{"guard-edit", map[string]any{"tool_name": "Edit", "agent_type": "rune:desarrollador", "tool_input": map[string]any{"file_path": filepath.Join(root, "pago_test.go")}}},
		{"gate", map[string]any{"hook_event_name": "SubagentStop", "cwd": root}},
	}
	for _, p := range payloads {
		data, _ := json.Marshal(p.payload)
		var stderr bytes.Buffer
		if code := Run(p.hook, bytes.NewReader(data), &stderr, env); code != 2 {
			t.Fatalf("%s: se esperaba un bloqueo (2), llegó %d: %s", p.hook, code, stderr.String())
		}
	}

	logData, err := os.ReadFile(filepath.Join(root, ".rune", "runs", "EP-02-H1.jsonl"))
	if err != nil {
		t.Fatalf("los bloqueos deben quedar en el registro de la historia: %v", err)
	}
	text := string(logData)
	for _, want := range []string{`"hook":"guard-bash"`, `"hook":"guard-edit"`, `"tipo":"gate"`} {
		if !strings.Contains(text, want) {
			t.Errorf("el registro no contiene %s:\n%s", want, text)
		}
	}
	if strings.Contains(text, "FAIL") {
		t.Error("el motivo guardado es la primera línea, sin la salida del comando")
	}
}

// TestDefaultEnvCurrentBranch usa git de verdad: la rama se lee también en
// un repo recién creado, sin commits.
func TestDefaultEnvCurrentBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no está instalado")
	}
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"checkout", "-q", "-b", "feat/ep-03-h2"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if got := DefaultEnv().CurrentBranch(dir); got != "feat/ep-03-h2" {
		t.Fatalf("rama = %q, se esperaba feat/ep-03-h2", got)
	}
}

func TestDefaultEnvRunners(t *testing.T) {
	env := DefaultEnv()
	if out, err := env.Shell(t.TempDir(), "echo hola && exit 0"); err != nil || !strings.Contains(out, "hola") {
		t.Fatalf("Shell: %q %v", out, err)
	}
	if _, err := env.Shell(t.TempDir(), "exit 3"); err == nil {
		t.Fatal("Shell debe devolver el error de un comando que falla")
	}
	if _, err := exec.LookPath("git"); err == nil {
		if err := env.Run(t.TempDir(), []string{"git", "--version"}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if err := env.Run(t.TempDir(), []string{"git", "no-existe"}); err == nil {
			t.Fatal("Run debe devolver el error")
		}
	}
}

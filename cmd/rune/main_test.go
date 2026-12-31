package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

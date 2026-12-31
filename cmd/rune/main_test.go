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

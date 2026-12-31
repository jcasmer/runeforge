package spec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var catalog = map[string]bool{"go-hexagonal": true, "go-testing": true}

const validEpic = `---
id: EP-01
titulo: Conciliación bancaria
skills: [go-hexagonal, go-testing]
hooks: []
listo_cuando:
  - pruebas de conciliación en verde
---

# Cuerpo
`

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"válido", validEpic, ""},
		{"sin encabezado", "# hola\n", "primera línea"},
		{"sin cierre", "---\nid: EP-01\n", "no se cierra"},
		{"sin dos puntos", "---\nid EP-01\n---\n", "clave: valor"},
		{"lista sin cerrar", "---\nskills: [a, b\n---\n", "lista sin cerrar"},
		{"elemento sin clave", "---\n  - suelto\n---\n", "sin clave"},
		{"clave repetida", "---\nid: a\nid: b\n---\n", "repetida"},
		{"sangría inesperada", "---\n  id: a\n---\n", "sangría"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := parseFrontmatter([]byte(tt.input))
			checkErr(t, err, tt.wantErr)
		})
	}
}

func TestParseEpicReadsFields(t *testing.T) {
	e, err := ParseEpic([]byte(validEpic))
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != "EP-01" || len(e.Skills) != 2 || len(e.Hooks) != 0 || len(e.ListoCuando) != 1 {
		t.Fatalf("épica mal leída: %+v", e)
	}
}

func TestEpicFeature(t *testing.T) {
	e, err := ParseEpic([]byte(strings.Replace(validEpic, "hooks: []", "hooks: []\nfeature: reembolsos", 1)))
	if err != nil || e.Feature != "reembolsos" {
		t.Fatalf("feature: %+v %v", e, err)
	}
	if errs := e.Validate(catalog); len(errs) != 0 {
		t.Fatalf("una feature válida: %v", errs)
	}
	e.Feature = "Mal Nombre"
	errs := e.Validate(catalog)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "nombre de un incremento") {
		t.Fatalf("feature inválida: %v", errs)
	}
	if base, _ := ParseEpic([]byte(validEpic)); base.Feature != "" {
		t.Fatal("sin feature, la épica es de la base")
	}
}

func TestParseEpicShape(t *testing.T) {
	tests := []struct {
		name    string
		replace [2]string
		wantErr string
	}{
		{"falta listo_cuando", [2]string{"listo_cuando:\n  - pruebas de conciliación en verde\n", ""}, `falta "listo_cuando"`},
		{"skills como texto", [2]string{"skills: [go-hexagonal, go-testing]", "skills: go-hexagonal"}, `"skills" debe ser una lista`},
		{"clave desconocida", [2]string{"hooks: []", "hooks: []\nprioridad: alta"}, "claves desconocidas"},
		{"feature como lista", [2]string{"hooks: []", "hooks: []\nfeature: [a, b]"}, `"feature" debe ser un texto`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseEpic([]byte(strings.Replace(validEpic, tt.replace[0], tt.replace[1], 1)))
			checkErr(t, err, tt.wantErr)
		})
	}
}

func TestEpicValidate(t *testing.T) {
	base := Epic{ID: "EP-01", Titulo: "t", Skills: []string{"go-hexagonal"}, ListoCuando: []string{"c"}}
	tests := []struct {
		name    string
		edit    func(*Epic)
		wantErr string
	}{
		{"válida", func(*Epic) {}, ""},
		{"skill inexistente", func(e *Epic) { e.Skills = []string{"no-existe"} }, `"no-existe" no existe`},
		{"sin skills", func(e *Epic) { e.Skills = nil }, "skills vacía"},
		{"skill repetida", func(e *Epic) { e.Skills = []string{"go-testing", "go-testing"} }, "repetida"},
		{"listo_cuando vacío", func(e *Epic) { e.ListoCuando = nil }, "listo_cuando vacío"},
		{"id mal formado", func(e *Epic) { e.ID = "EPICA-1" }, "forma EP-01"},
		{"sin titulo", func(e *Epic) { e.Titulo = "" }, "titulo vacío"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := base
			tt.edit(&e)
			checkErr(t, errors.Join(e.Validate(catalog)...), tt.wantErr)
		})
	}
}

func TestValidateStories(t *testing.T) {
	epics := map[string]bool{"EP-01": true}
	ok := Story{ID: "EP-01-H1", Epica: "EP-01", Titulo: "t", Criterios: []string{"c"}}
	tests := []struct {
		name    string
		stories func() []Story
		wantErr string
	}{
		{"válidas", func() []Story { return []Story{ok} }, ""},
		{"id repetido", func() []Story { return []Story{ok, ok} }, "id repetido"},
		{"épica inexistente", func() []Story {
			s := ok
			s.ID, s.Epica = "EP-09-H1", "EP-09"
			return []Story{s}
		}, `"EP-09" no existe`},
		{"id de otra épica", func() []Story { s := ok; s.ID = "EP-02-H1"; return []Story{s} }, "no corresponde"},
		{"sin criterios", func() []Story { s := ok; s.Criterios = nil; return []Story{s} }, "sin criterios"},
		{"más de 3 intentos", func() []Story { s := ok; s.Intentos = 4; return []Story{s} }, "fuera de 0 a 3"},
		{"id mal formado", func() []Story { s := ok; s.ID = "H1"; return []Story{s} }, "forma EP-01-H1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkErr(t, errors.Join(ValidateStories(tt.stories(), epics)...), tt.wantErr)
		})
	}
}

func TestParseStoriesRejectsUnknownFields(t *testing.T) {
	_, err := ParseStories([]byte(`{"historias":[{"id":"EP-01-H1","prioridad":"alta"}]}`))
	checkErr(t, err, "unknown field")
}

func TestValidateDir(t *testing.T) {
	skills := t.TempDir()
	mustWrite(t, filepath.Join(skills, "go-hexagonal", "SKILL.md"), "---\nname: go-hexagonal\n---\n")
	mustWrite(t, filepath.Join(skills, "go-testing", "SKILL.md"), "---\nname: go-testing\n---\n")
	mustWrite(t, filepath.Join(skills, "status", "SKILL.md"), "---\nname: status\ndisable-model-invocation: true\n---\n")

	stories := `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`

	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{"válida", map[string]string{"epics/EP-01.md": validEpic, "stories.json": stories}, ""},
		{"sin historias todavía", map[string]string{"epics/EP-01.md": validEpic}, ""},
		{"sin épicas", map[string]string{"stories.json": stories}, "no hay épicas"},
		{"nombre de archivo distinto al id", map[string]string{"epics/otra.md": validEpic}, "debería llamarse EP-01.md"},
		{"skill de flujo asignada a una épica", map[string]string{
			"epics/EP-01.md": strings.Replace(validEpic, "skills: [go-hexagonal, go-testing]", "skills: [status]", 1),
		}, `skill "status" no existe en el catálogo`},
		{"historia de épica inexistente", map[string]string{
			"epics/EP-01.md": validEpic,
			"stories.json":   strings.ReplaceAll(stories, "EP-01", "EP-02"),
		}, `"EP-02" no existe`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for p, c := range tt.files {
				mustWrite(t, filepath.Join(dir, p), c)
			}
			checkErr(t, errors.Join(ValidateDir(dir, skills)...), tt.wantErr)
		})
	}
}

// TestExampleIsValid mantiene el ejemplo del repositorio siempre válido.
func TestExampleIsValid(t *testing.T) {
	if errs := ValidateDir("../../examples/minimal/.rune", "../../skills"); len(errs) > 0 {
		t.Fatalf("el ejemplo no es válido: %v", errors.Join(errs...))
	}
}

func checkErr(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Fatalf("error inesperado: %v", err)
	case want != "" && err == nil:
		t.Fatalf("se esperaba un error con %q", want)
	case want != "" && !strings.Contains(err.Error(), want):
		t.Fatalf("error %q no contiene %q", err, want)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidateDirRejectsUnknownHook(t *testing.T) {
	skills := t.TempDir()
	mustWrite(t, filepath.Join(skills, "go-hexagonal", "SKILL.md"), "---\nname: go-hexagonal\n---\n")
	mustWrite(t, filepath.Join(skills, "go-testing", "SKILL.md"), "---\nname: go-testing\n---\n")

	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "epics", "EP-01.md"), strings.Replace(validEpic, "hooks: []", "hooks: [guard-edit, deploy]", 1))

	errs := ValidateDir(dir, skills)
	checkErr(t, errors.Join(errs...), `hook desconocido "deploy"`)
	if len(errs) != 1 {
		t.Fatalf("guard-edit está en el catálogo; se esperaba un solo error: %v", errs)
	}
}

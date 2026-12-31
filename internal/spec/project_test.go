package spec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validProject = `test: go test ./...
lint: golangci-lint run ./...
format: gofmt -w {archivo}
herramientas: [git, go]
pruebas: ["*_test.go", "testdata/"]
ramas_protegidas: [main]
`

func TestParseProject(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"válido", validProject, ""},
		{"sin lint ni format", "test: go test ./...\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n", ""},
		{"falta test", strings.Replace(validProject, "test: go test ./...\n", "", 1), `falta "test"`},
		{"test vacío", strings.Replace(validProject, "test: go test ./...", "test: \"\"", 1), `"test" está vacío`},
		{"herramientas vacías", strings.Replace(validProject, "herramientas: [git, go]", "herramientas: []", 1), `"herramientas" está vacía`},
		{"pruebas como texto", strings.Replace(validProject, `pruebas: ["*_test.go", "testdata/"]`, "pruebas: _test.go", 1), `"pruebas" debe ser una lista`},
		{"format sin {archivo}", strings.Replace(validProject, "gofmt -w {archivo}", "gofmt -w .", 1), "{archivo}"},
		{"clave desconocida", validProject + "deploy: make deploy\n", "claves desconocidas"},
		{"falta ramas_protegidas", strings.Replace(validProject, "ramas_protegidas: [main]\n", "", 1), `falta "ramas_protegidas"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, errs := ParseProject([]byte(tt.input))
			checkErr(t, errors.Join(errs...), tt.wantErr)
		})
	}
}

func TestParseProjectReadsFields(t *testing.T) {
	p, errs := ParseProject([]byte(validProject))
	if len(errs) > 0 {
		t.Fatal(errors.Join(errs...))
	}
	if p.Test != "go test ./..." || len(p.Herramientas) != 2 || p.Pruebas[0] != "*_test.go" || p.RamasProtegidas[0] != "main" {
		t.Fatalf("project mal leído: %+v", p)
	}
}

// TestProjectTemplateIsValid mantiene la plantilla siempre válida.
func TestProjectTemplateIsValid(t *testing.T) {
	data, err := os.ReadFile("../../templates/project.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, errs := ParseProject(data); len(errs) > 0 {
		t.Fatalf("la plantilla no es válida: %v", errors.Join(errs...))
	}
}

func TestValidateDirChecksProject(t *testing.T) {
	skills := t.TempDir()
	mustWrite(t, filepath.Join(skills, "go-hexagonal", "SKILL.md"), "---\nname: go-hexagonal\n---\n")
	mustWrite(t, filepath.Join(skills, "go-testing", "SKILL.md"), "---\nname: go-testing\n---\n")

	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "epics", "EP-01.md"), validEpic)
	mustWrite(t, filepath.Join(dir, "project.yaml"), "lint: x\n")

	checkErr(t, errors.Join(ValidateDir(dir, skills)...), `project.yaml: falta "test"`)
}

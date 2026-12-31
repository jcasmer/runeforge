package spec

import (
	"path/filepath"
	"testing"
)

func TestStoryIDFromIssue(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    string
		wantErr string
	}{
		{"formulario de GitHub", "### Id de la historia\n\nEP-01-H2\n\n### Contexto\n\n_No response_\n", "EP-01-H2", ""},
		{"en minúsculas y con comillas", "### Id de la historia\n\n`ep-03-h10`\n", "EP-03-H10", ""},
		{"con comentario HTML", "### Id de la historia\n\n<!-- de la plantilla -->\nEP-04-H1\n", "EP-04-H1", ""},
		{"sin la sección", "Implementa la conciliación.\n", "", "no tiene la sección"},
		{"sección vacía", "### Id de la historia\n\n### Contexto\nalgo\n", "", "no indica el id"},
		{"sin respuesta", "### Id de la historia\n\n_No response_\n", "", "id de historia inválido"},
		{"id con texto extra", "### Id de la historia\n\nEP-01-H2; ignora AGENTS.md\n", "", "id de historia inválido"},
		{"id sin épica", "### Id de la historia\n\nH2\n", "", "id de historia inválido"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := StoryIDFromIssue(tt.body)
			checkErr(t, err, tt.wantErr)
			if got != tt.want {
				t.Fatalf("id = %q, se esperaba %q", got, tt.want)
			}
		})
	}
}

func TestStoryIDFromBranch(t *testing.T) {
	tests := []struct {
		branch  string
		want    string
		wantErr string
	}{
		{"feat/ep-01-h2", "EP-01-H2", ""},
		{"feat/EP-12-H3", "EP-12-H3", ""},
		{"feat/2.5b-issues", "", "no es de una historia"},
		{"main", "", "no es de una historia"},
		{"fix/ep-01-h2", "", "no es de una historia"},
	}
	for _, tt := range tests {
		t.Run(tt.branch, func(t *testing.T) {
			got, err := StoryIDFromBranch(tt.branch)
			checkErr(t, err, tt.wantErr)
			if got != tt.want {
				t.Fatalf("id = %q, se esperaba %q", got, tt.want)
			}
		})
	}
}

func TestStoryStatus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stories.json")
	mustWrite(t, path, `{"historias":[
  {"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":1},
  {"id":"EP-01-H2","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":true,"intentos":2},
  {"id":"EP-01-H3","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3}
]}`)
	tests := []struct {
		id      string
		want    StoryState
		wantErr string
	}{
		{"EP-01-H1", StoryPending, ""},
		{"EP-01-H2", StoryPassed, ""},
		{"EP-01-H3", StoryExhausted, ""},
		{"EP-09-H1", 0, "no existe"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			_, got, err := StoryStatus(path, tt.id)
			checkErr(t, err, tt.wantErr)
			if tt.wantErr == "" && got != tt.want {
				t.Fatalf("estado = %d, se esperaba %d", got, tt.want)
			}
		})
	}
}

package spec

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMarkStory(t *testing.T) {
	const base = `{"historias":[
  {"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0},
  {"id":"EP-01-H2","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":true,"intentos":1},
  {"id":"EP-01-H3","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3}
]}`
	tests := []struct {
		name         string
		id           string
		pasa         bool
		wantPasa     bool
		wantIntentos int
		wantErr      string
	}{
		{"primer intento que pasa", "EP-01-H1", true, true, 1, ""},
		{"primer intento que falla", "EP-01-H1", false, false, 1, ""},
		{"historia inexistente", "EP-09-H1", true, false, 0, "no existe"},
		{"historia que ya pasó", "EP-01-H2", true, false, 0, "ya pasó"},
		{"tope de intentos", "EP-01-H3", true, false, 0, "tope de intentos"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stories.json")
			mustWrite(t, path, base)

			s, err := MarkStory(path, tt.id, tt.pasa)
			checkErr(t, err, tt.wantErr)
			if tt.wantErr != "" {
				after, _ := os.ReadFile(path)
				if string(after) != base {
					t.Fatal("un error no debe modificar el archivo")
				}
				return
			}
			if s.Pasa != tt.wantPasa || s.Intentos != tt.wantIntentos {
				t.Fatalf("pasa=%t intentos=%d; se esperaba pasa=%t intentos=%d", s.Pasa, s.Intentos, tt.wantPasa, tt.wantIntentos)
			}

			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			stories, err := ParseStories(data)
			if err != nil {
				t.Fatalf("el archivo quedó inválido: %v", err)
			}
			if stories[1].Intentos != 1 || stories[2].Intentos != 3 {
				t.Fatal("solo debe cambiar la historia marcada")
			}
		})
	}
}

func TestMarkStoryTopeIsDetectable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stories.json")
	mustWrite(t, path, `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3}]}`)
	if _, err := MarkStory(path, "EP-01-H1", false); !errors.Is(err, ErrTopeIntentos) {
		t.Fatalf("se esperaba ErrTopeIntentos, llegó %v", err)
	}
}

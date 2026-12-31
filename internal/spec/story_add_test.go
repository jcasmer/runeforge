package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddStories(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"EP-01", "EP-04"} {
		p := filepath.Join(dir, "epics", id+".md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	story := func(id, epic string, extra string) string {
		return `{"id":"` + id + `","epica":"` + epic + `","titulo":"t","criterios":["c"],"pasa":false,"intentos":0` + extra + `}`
	}
	wrap := func(items ...string) []byte { return []byte(`{"historias":[` + strings.Join(items, ",") + `]}`) }

	// Sin stories.json: lo crea.
	added, err := AddStories(dir, wrap(story("EP-01-H1", "EP-01", "")))
	if err != nil || len(added) != 1 {
		t.Fatalf("crear: %v %v", added, err)
	}
	// La historia que ya existe y avanzó no se toca.
	if _, err := MarkStory(filepath.Join(dir, "stories.json"), "EP-01-H1", true); err != nil {
		t.Fatal(err)
	}
	added, err = AddStories(dir, wrap(story("EP-04-H1", "EP-04", ""), story("EP-04-H2", "EP-04", "")))
	if err != nil || len(added) != 2 {
		t.Fatalf("agregar: %v %v", added, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "stories.json"))
	all, _ := ParseStories(data)
	if len(all) != 3 || !all[0].Pasa || all[0].Intentos != 1 || all[2].ID != "EP-04-H2" {
		t.Fatalf("stories.json: %+v", all)
	}

	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"repetida":      {wrap(story("EP-01-H1", "EP-01", "")), "ya está en stories.json"},
		"con intentos":  {[]byte(`{"historias":[{"id":"EP-04-H3","epica":"EP-04","titulo":"t","criterios":["c"],"pasa":false,"intentos":2}]}`), "empieza en pasa false"},
		"ya pasó":       {[]byte(`{"historias":[{"id":"EP-04-H3","epica":"EP-04","titulo":"t","criterios":["c"],"pasa":true,"intentos":0}]}`), "empieza en pasa false"},
		"con estado":    {wrap(story("EP-04-H3", "EP-04", `,"estado":"replanear"`)), "empieza en pasa false"},
		"épica que no":  {wrap(story("EP-09-H1", "EP-09", "")), `la épica "EP-09" no existe`},
		"sin criterios": {[]byte(`{"historias":[{"id":"EP-04-H3","epica":"EP-04","titulo":"t","criterios":[],"pasa":false,"intentos":0}]}`), "sin criterios"},
		"vacío":         {wrap(), "no trae historias"},
		"campo de más":  {[]byte(`{"historias":[{"id":"EP-04-H3","epica":"EP-04","titulo":"t","criterios":["c"],"pasa":false,"intentos":0,"x":1}]}`), "historias nuevas"},
		"JSON roto":     {[]byte(`{`), "historias nuevas"},
	} {
		if _, err := AddStories(dir, tc.data); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, se esperaba %q", name, err, tc.want)
		}
	}
	after, _ := os.ReadFile(filepath.Join(dir, "stories.json"))
	if string(after) != string(data) {
		t.Fatal("un intento rechazado no cambia stories.json")
	}

	if err := os.WriteFile(filepath.Join(dir, "stories.json"), []byte("{roto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AddStories(dir, wrap(story("EP-04-H3", "EP-04", ""))); err == nil {
		t.Fatal("stories.json roto")
	}
}

func TestEpicIDs(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "epics"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"EP-01.md", "EP-02.md", "notas.md"} {
		if err := os.WriteFile(filepath.Join(dir, "epics", name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := EpicIDs(dir)
	if err != nil || len(ids) != 2 || !ids["EP-01"] || ids["notas"] {
		t.Fatalf("%v %v", ids, err)
	}
}

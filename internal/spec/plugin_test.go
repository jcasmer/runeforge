package spec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	pluginSkills = "../../skills"
	pluginAgents = "../../agents"
	pluginPrefix = "rune:"
)

// TestSkillsHaveCompleteHeader revisa que cada skill tenga nombre igual a su
// carpeta y una descripción: es lo único que el agente ve antes de cargarla.
func TestSkillsHaveCompleteHeader(t *testing.T) {
	dirs, err := os.ReadDir(pluginSkills)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		t.Run(d.Name(), func(t *testing.T) {
			fields := mustFrontmatter(t, filepath.Join(pluginSkills, d.Name(), "SKILL.md"))
			if got := fields["name"].Scalar; got != d.Name() {
				t.Errorf("name = %q, debe ser %q", got, d.Name())
			}
			if len(fields["description"].Scalar) < 40 {
				t.Errorf("description demasiado corta para que el agente sepa cuándo usarla")
			}
		})
	}
}

// TestWorkflowSkillsAreExcludedFromCatalog evita que una épica asigne un
// comando de flujo como si fuera conocimiento.
func TestWorkflowSkillsAreExcludedFromCatalog(t *testing.T) {
	catalog, err := LoadSkillCatalog(pluginSkills)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"status", "feature", "historia", "epica", "revisar-pr"} {
		if catalog[s] {
			t.Errorf("%q es un comando de flujo y no debe estar en el catálogo", s)
		}
	}
	for _, s := range []string{"go-hexagonal", "go-practices", "go-testing", "postgres-migrations", "vue-quasar", "security-review"} {
		if !catalog[s] {
			t.Errorf("%q debería estar en el catálogo", s)
		}
	}
}

// TestAgents revisa el encabezado de cada rol, las skills que precarga y las
// herramientas que no debe tener.
func TestAgents(t *testing.T) {
	catalog, err := LoadSkillCatalog(pluginSkills)
	if err != nil {
		t.Fatal(err)
	}

	forbidden := map[string][]string{
		"analista":      {"Edit", "Bash"},
		"ba":            {"Edit", "Bash"},
		"arquitecto":    {"Edit", "Bash"},
		"planificador":  {"Edit", "Bash"},
		"qa":            nil,
		"desarrollador": nil,
		"tech-lead":     {"Edit", "Write"},
	}

	files, err := filepath.Glob(filepath.Join(pluginAgents, "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range files {
		role := strings.TrimSuffix(filepath.Base(f), ".md")
		found = append(found, role)
		t.Run(role, func(t *testing.T) {
			fields := mustFrontmatter(t, f)
			if got := fields["name"].Scalar; got != role {
				t.Errorf("name = %q, debe ser %q", got, role)
			}
			if strings.Contains(role, ":") {
				t.Errorf("el nombre de un subagente no puede tener ':'")
			}
			if fields["description"].Scalar == "" {
				t.Error("falta description")
			}

			tools := splitTools(fields["tools"].Scalar)
			if len(tools) == 0 {
				t.Error("tools vacío: cada rol declara sus herramientas")
			}
			// El alcance que aplican los guardias fuera de Claude Code tiene
			// que ser el mismo que la lista tools.
			want := EditAll
			switch {
			case !slices.Contains(tools, "Write") && !slices.Contains(tools, "Edit"):
				want = EditNone
			case !slices.Contains(tools, "Edit"):
				want = EditDocs
			}
			if got, ok := RoleEdits[role]; !ok || got != want {
				t.Errorf("RoleEdits[%s] = %q, tools dice %q", role, got, want)
			}
			for _, bad := range forbidden[role] {
				if slices.Contains(tools, bad) {
					t.Errorf("el rol %s no debe tener la herramienta %s", role, bad)
				}
			}

			for _, s := range fields["skills"].List {
				name, ok := strings.CutPrefix(s, pluginPrefix)
				if !ok {
					t.Errorf("skill %q debe llevar el prefijo %s", s, pluginPrefix)
				}
				if !catalog[name] {
					t.Errorf("skill %q no existe o es un comando de flujo, que no se puede precargar", s)
				}
			}
		})
	}

	for role := range forbidden {
		if !slices.Contains(found, role) {
			t.Errorf("falta el rol %s en agents/", role)
		}
	}
}

func splitTools(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func mustFrontmatter(t *testing.T, path string) map[string]Field {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fields, _, err := parseFrontmatter(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return fields
}

// TestHooksUseCatalog revisa que hooks.json solo llame a hooks del catálogo
// y que cada hook del catálogo esté conectado.
func TestHooksUseCatalog(t *testing.T) {
	data, err := os.ReadFile("../../hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("hooks.json inválido: %v", err)
	}
	used := map[string]bool{}
	for event, groups := range cfg.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				name, ok := strings.CutPrefix(h.Command, "rune hook ")
				if !ok || !slices.Contains(HookNames, name) {
					t.Errorf("%s: comando %q no es un hook del catálogo", event, h.Command)
				}
				used[name] = true
			}
		}
	}
	for _, n := range HookNames {
		if !used[n] {
			t.Errorf("el hook %s está en el catálogo pero no en hooks.json", n)
		}
	}
}

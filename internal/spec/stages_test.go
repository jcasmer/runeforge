package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const projectBase = "test: go test ./...\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n"

func knowledge(name string) string {
	return "---\nname: " + name + "\ndescription: x\n---\n\ncuerpo\n"
}

func catalogDirs(t *testing.T) (plugin, project string) {
	t.Helper()
	root := t.TempDir()
	plugin = filepath.Join(root, "skills")
	project = filepath.Join(root, ".rune", "skills")
	mustWrite(t, filepath.Join(plugin, "go-hexagonal", "SKILL.md"), knowledge("go-hexagonal"))
	mustWrite(t, filepath.Join(plugin, "go-testing", "SKILL.md"), knowledge("go-testing"))
	mustWrite(t, filepath.Join(plugin, "feature", "SKILL.md"), "---\nname: feature\ndescription: x\ndisable-model-invocation: true\n---\n")
	mustWrite(t, filepath.Join(project, "crear-epicas", "SKILL.md"), knowledge("crear-epicas"))
	return plugin, project
}

func TestParseProjectStageSkills(t *testing.T) {
	p, errs := ParseProject([]byte(projectBase + "skills_planificador: [crear-epicas, go-hexagonal]\nskills_tech_lead: [go-testing]\n"))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if got := strings.Join(p.Skills["planificador"], ","); got != "crear-epicas,go-hexagonal" {
		t.Fatalf("planificador: %q", got)
	}
	if got := strings.Join(p.Skills["tech-lead"], ","); got != "go-testing" {
		t.Fatalf("skills_tech_lead es la etapa tech-lead: %q", got)
	}

	for name, tc := range map[string]struct{ yaml, want string }{
		"etapa desconocida": {"skills_ux: [a]\n", "etapa desconocida"},
		"no es lista":       {"skills_qa: go-testing\n", "debe ser una lista"},
		"repetida":          {"skills_qa: [a, a]\n", "repite la skill"},
	} {
		_, errs := ParseProject([]byte(projectBase + tc.yaml))
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), tc.want) {
			t.Errorf("%s: %v", name, errs)
		}
	}
}

func TestStageSkillsIncompleteProject(t *testing.T) {
	// En la planeación project.yaml puede tener solo las skills.
	stages, errs := StageSkills([]byte("skills_analista: [recolectar]\n"))
	if len(errs) != 0 || stages["analista"][0] != "recolectar" {
		t.Fatalf("%v %v", stages, errs)
	}
	if _, errs := StageSkills([]byte("skills_qa: [\n")); len(errs) == 0 {
		t.Fatal("YAML inválido")
	}
}

func TestLoadCatalog(t *testing.T) {
	plugin, project := catalogDirs(t)
	cat, err := LoadCatalog(plugin, project)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cat["feature"]; ok {
		t.Fatal("las skills de flujo no entran al catálogo")
	}
	if s := cat["crear-epicas"]; !s.Proyecto || !strings.HasSuffix(s.Ruta, filepath.Join(".rune", "skills", "crear-epicas", "SKILL.md")) {
		t.Fatalf("skill del proyecto: %+v", s)
	}
	if s := cat["go-testing"]; s.Proyecto {
		t.Fatal("go-testing es del plugin")
	}
	if cat2, err := LoadCatalog(plugin, filepath.Join(t.TempDir(), "no-existe")); err != nil || len(cat2) != 2 {
		t.Fatalf("sin skills del proyecto: %v %v", cat2, err)
	}

	mustWrite(t, filepath.Join(project, "go-testing", "SKILL.md"), knowledge("go-testing"))
	if _, err := LoadCatalog(plugin, project); err == nil || !strings.Contains(err.Error(), "ya hay una skill del plugin") {
		t.Fatalf("un nombre repetido es ambiguo: %v", err)
	}
}

func TestLoadCatalogProjectWorkflowSkill(t *testing.T) {
	plugin, project := catalogDirs(t)
	mustWrite(t, filepath.Join(project, "mi-flujo", "SKILL.md"), "---\nname: mi-flujo\ndescription: x\ndisable-model-invocation: true\n---\n")
	if _, err := LoadCatalog(plugin, project); err == nil || !strings.Contains(err.Error(), "no puede ser de flujo") {
		t.Fatalf("%v", err)
	}
}

func TestSkillsFor(t *testing.T) {
	plugin, project := catalogDirs(t)
	cat, err := LoadCatalog(plugin, project)
	if err != nil {
		t.Fatal(err)
	}
	stages := map[string][]string{"qa": {"go-testing"}, "planificador": {"crear-epicas"}}
	names := func(ss []Skill) string {
		var out []string
		for _, s := range ss {
			out = append(out, s.Nombre)
		}
		return strings.Join(out, ",")
	}

	got, err := SkillsFor("qa", stages, []string{"go-hexagonal", "go-testing"}, cat)
	if err != nil || names(got) != "go-testing,go-hexagonal" {
		t.Fatalf("qa suma las de la épica sin repetir: %q %v", names(got), err)
	}
	got, err = SkillsFor("planificador", stages, []string{"go-hexagonal"}, cat)
	if err != nil || names(got) != "crear-epicas" {
		t.Fatalf("la planeación no recibe las de una épica: %q %v", names(got), err)
	}
	if got, err := SkillsFor("ba", stages, nil, cat); err != nil || len(got) != 0 {
		t.Fatalf("sin skills declaradas no hay extra: %v %v", got, err)
	}
	if _, err := SkillsFor("ux", stages, nil, cat); err == nil {
		t.Fatal("etapa desconocida")
	}
	if _, err := SkillsFor("qa", map[string][]string{"qa": {"nada"}}, nil, cat); err == nil {
		t.Fatal("skill inexistente")
	}
}

func TestValidateDirStageSkills(t *testing.T) {
	plugin, project := catalogDirs(t)
	dir := filepath.Dir(project)
	mustWrite(t, filepath.Join(dir, "epics", "EP-01.md"), "---\nid: EP-01\ntitulo: Pagos\nskills: [crear-epicas]\nhooks: [gate]\nlisto_cuando: [cobra]\n---\n\nCuerpo.\n")
	mustWrite(t, filepath.Join(dir, "project.yaml"), projectBase+"skills_planificador: [crear-epicas]\nskills_qa: [go-testing]\n")
	if errs := ValidateDir(dir, plugin); len(errs) != 0 {
		t.Fatalf("una épica y una etapa pueden usar skills del proyecto: %v", errs)
	}

	mustWrite(t, filepath.Join(dir, "project.yaml"), projectBase+"skills_qa: [no-existe, feature]\n")
	errs := ValidateDir(dir, plugin)
	if len(errs) != 2 || !strings.Contains(errs[0].Error(), `skills_qa: la skill "no-existe"`) || !strings.Contains(errs[1].Error(), `"feature"`) {
		t.Fatalf("una etapa solo asigna skills de conocimiento que existen: %v", errs)
	}
}

func TestResolveStageSkills(t *testing.T) {
	plugin, project := catalogDirs(t)
	dir := filepath.Dir(project)
	if got, err := ResolveStageSkills(dir, plugin, "planificador", ""); err != nil || len(got) != 0 {
		t.Fatalf("sin project.yaml no hay skills extra: %v %v", got, err)
	}
	mustWrite(t, filepath.Join(dir, "project.yaml"), "skills_planificador: [crear-epicas]\nskills_tech_lead: [go-testing]\n")
	mustWrite(t, filepath.Join(dir, "stories.json"), `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0},{"id":"EP-02-H1","epica":"EP-02","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`)
	mustWrite(t, filepath.Join(dir, "epics", "EP-01.md"), "---\nid: EP-01\ntitulo: T\nskills: [go-hexagonal]\nhooks: [gate]\nlisto_cuando: [x]\n---\n")
	mustWrite(t, filepath.Join(dir, "epics", "EP-02.md"), "no es una épica")

	got, err := ResolveStageSkills(dir, plugin, "tech-lead", "EP-01-H1")
	if err != nil || len(got) != 2 || got[0].Nombre != "go-testing" || got[1].Nombre != "go-hexagonal" {
		t.Fatalf("tech lead: %+v %v", got, err)
	}
	if got, err := ResolveStageSkills(dir, plugin, "planificador", ""); err != nil || len(got) != 1 || !got[0].Proyecto {
		t.Fatalf("planificador: %+v %v", got, err)
	}

	for name, tc := range map[string]struct{ etapa, historia, want string }{
		"etapa desconocida":       {"ux", "", "etapa desconocida"},
		"historia sin id":         {"qa", "", "indica -historia"},
		"planeación con historia": {"ba", "EP-01-H1", "es de planeación"},
		"id inválido":             {"qa", "../x", "inválido"},
		"historia inexistente":    {"qa", "EP-03-H1", "no está en stories.json"},
		"épica rota":              {"qa", "EP-02-H1", "EP-02"},
	} {
		if _, err := ResolveStageSkills(dir, plugin, tc.etapa, tc.historia); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}

	mustWrite(t, filepath.Join(dir, "epics", "EP-02.md"), "")
	if err := os.Remove(filepath.Join(dir, "epics", "EP-02.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveStageSkills(dir, plugin, "qa", "EP-02-H1"); err == nil || !strings.Contains(err.Error(), "no se pudo leer la épica") {
		t.Errorf("épica que falta: %v", err)
	}
	mustWrite(t, filepath.Join(dir, "project.yaml"), "skills_ux: [a]\n")
	if _, err := ResolveStageSkills(dir, plugin, "ba", ""); err == nil || !strings.Contains(err.Error(), "project.yaml") {
		t.Errorf("project.yaml inválido: %v", err)
	}
	if _, err := ResolveStageSkills(dir, filepath.Join(dir, "no-existe"), "ba", ""); err == nil {
		t.Error("sin catálogo del plugin")
	}
	if err := os.Remove(filepath.Join(dir, "project.yaml")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "stories.json"), "{roto")
	if _, err := ResolveStageSkills(dir, plugin, "qa", "EP-01-H1"); err == nil {
		t.Error("stories.json roto")
	}
	if err := os.Remove(filepath.Join(dir, "stories.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveStageSkills(dir, plugin, "qa", "EP-01-H1"); err == nil {
		t.Error("sin stories.json")
	}
}

func TestLoadCatalogBadSkill(t *testing.T) {
	plugin, project := catalogDirs(t)
	mustWrite(t, filepath.Join(project, "rota", "SKILL.md"), "sin encabezado")
	if _, err := LoadCatalog(plugin, project); err == nil || !strings.Contains(err.Error(), "rota") {
		t.Fatalf("un SKILL.md sin encabezado: %v", err)
	}
	mustWrite(t, filepath.Join(project, "suelto.md"), "no es carpeta")
	if err := os.Remove(filepath.Join(project, "rota", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if cat, err := LoadCatalog(plugin, project); err != nil || len(cat) != 3 {
		t.Fatalf("archivos sueltos y carpetas sin SKILL.md se ignoran: %v %v", cat, err)
	}
}

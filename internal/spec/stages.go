package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Etapas son los roles del flujo que pueden recibir skills desde
// project.yaml, en el orden en que trabajan.
var Etapas = []string{"analista", "ba", "arquitecto", "planificador", "qa", "desarrollador", "tech-lead"}

// EtapasDeHistoria son las etapas que trabajan sobre una historia: además de
// las de project.yaml, reciben las skills de su épica.
var EtapasDeHistoria = map[string]bool{"qa": true, "desarrollador": true, "tech-lead": true}

// stageKey es la clave de project.yaml para una etapa: skills_<etapa>, con
// guion bajo en lugar de guion (skills_tech_lead).
func stageKey(etapa string) string { return "skills_" + strings.ReplaceAll(etapa, "-", "_") }

// ValidEtapa dice si etapa es una de Etapas.
func ValidEtapa(etapa string) bool {
	for _, e := range Etapas {
		if e == etapa {
			return true
		}
	}
	return false
}

// isStageKey dice si una clave de project.yaml declara skills de una etapa.
func isStageKey(k string) bool { return strings.HasPrefix(k, "skills_") }

// parseStageSkills lee las claves skills_<etapa> de project.yaml. Son
// opcionales: una etapa sin clave no recibe skills extra.
func parseStageSkills(fields map[string]Field) (map[string][]string, []error) {
	var errs []error
	out := map[string][]string{}
	byKey := map[string]string{}
	for _, e := range Etapas {
		byKey[stageKey(e)] = e
	}
	var keys []string
	for k := range fields {
		if isStageKey(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		etapa, ok := byKey[k]
		if !ok {
			var valid []string
			for _, e := range Etapas {
				valid = append(valid, stageKey(e))
			}
			errs = append(errs, fmt.Errorf("etapa desconocida %q (válidas: %s)", k, strings.Join(valid, ", ")))
			continue
		}
		f := fields[k]
		if !f.IsList {
			errs = append(errs, fmt.Errorf("%q debe ser una lista, como [go-hexagonal]", k))
			continue
		}
		seen := map[string]bool{}
		for _, s := range f.List {
			if seen[s] {
				errs = append(errs, fmt.Errorf("%q repite la skill %q", k, s))
			}
			seen[s] = true
		}
		out[etapa] = f.List
	}
	return out, errs
}

// StageSkills lee solo las skills por etapa de project.yaml, aunque el
// resto del archivo todavía esté incompleto: en la planeación project.yaml
// puede existir antes de tener los comandos del proyecto.
func StageSkills(data []byte) (map[string][]string, []error) {
	fields, err := ParseFlatYAML(data)
	if err != nil {
		return nil, []error{err}
	}
	return parseStageSkills(fields)
}

// Skill es una skill de conocimiento del catálogo.
type Skill struct {
	Nombre   string
	Ruta     string // ruta de su SKILL.md
	Proyecto bool   // viene de .rune/skills del proyecto, no del plugin
}

// Catalog son las skills de conocimiento que el flujo puede asignar, por
// nombre: las del plugin y las propias del proyecto en .rune/skills.
type Catalog map[string]Skill

// Names devuelve el catálogo como conjunto, para validar épicas.
func (c Catalog) Names() map[string]bool {
	out := map[string]bool{}
	for n := range c {
		out[n] = true
	}
	return out
}

// LoadCatalog arma el catálogo con las skills del plugin (pluginDir) y las
// del proyecto (projectDir, normalmente .rune/skills; puede no existir). Las
// skills de flujo no entran. Una skill del proyecto no puede llamarse igual
// que una del plugin: sería ambiguo cuál se usa.
func LoadCatalog(pluginDir, projectDir string) (Catalog, error) {
	cat := Catalog{}
	if err := addSkills(cat, pluginDir, false); err != nil {
		return nil, err
	}
	if projectDir == "" {
		return cat, nil
	}
	if _, err := os.Stat(projectDir); errors.Is(err, os.ErrNotExist) {
		return cat, nil
	}
	if err := addSkills(cat, projectDir, true); err != nil {
		return nil, err
	}
	return cat, nil
}

func addSkills(cat Catalog, dir string, proyecto bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("no se pudo leer el catálogo de skills %s: %w", dir, err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name(), "SKILL.md")
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		workflow, err := IsWorkflowSkill(data)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if workflow {
			if proyecto {
				return fmt.Errorf("%s: una skill del proyecto no puede ser de flujo (disable-model-invocation)", path)
			}
			continue
		}
		if _, dup := cat[e.Name()]; dup {
			return fmt.Errorf("%s: ya hay una skill del plugin llamada %q; usa otro nombre", path, e.Name())
		}
		cat[e.Name()] = Skill{Nombre: e.Name(), Ruta: path, Proyecto: proyecto}
	}
	return nil
}

// ValidateStageSkills revisa que cada skill de cada etapa exista en el
// catálogo.
func ValidateStageSkills(stages map[string][]string, cat Catalog) []error {
	var errs []error
	for _, etapa := range Etapas {
		for _, s := range stages[etapa] {
			if _, ok := cat[s]; !ok {
				errs = append(errs, fmt.Errorf("%s: la skill %q no existe en el catálogo", stageKey(etapa), s))
			}
		}
	}
	return errs
}

// SkillsFor resuelve las skills de una etapa: las de project.yaml y, si es
// una etapa de historia, las de la épica de la historia. Sin repetir y en
// ese orden.
func SkillsFor(etapa string, stages map[string][]string, epicSkills []string, cat Catalog) ([]Skill, error) {
	if !ValidEtapa(etapa) {
		return nil, fmt.Errorf("etapa desconocida %q (válidas: %s)", etapa, strings.Join(Etapas, ", "))
	}
	names := append([]string{}, stages[etapa]...)
	if EtapasDeHistoria[etapa] {
		names = append(names, epicSkills...)
	}
	var out []Skill
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		s, ok := cat[n]
		if !ok {
			return nil, fmt.Errorf("la skill %q no existe en el catálogo", n)
		}
		out = append(out, s)
	}
	return out, nil
}

// ResolveStageSkills resuelve las skills de una etapa en un proyecto: lee
// las de project.yaml (si existe) y, en una etapa de historia, las de la
// épica de la historia. El catálogo suma las skills de runeDir/skills.
func ResolveStageSkills(runeDir, pluginSkills, etapa, historia string) ([]Skill, error) {
	if !ValidEtapa(etapa) {
		return nil, fmt.Errorf("etapa desconocida %q (válidas: %s)", etapa, strings.Join(Etapas, ", "))
	}
	if EtapasDeHistoria[etapa] && historia == "" {
		return nil, fmt.Errorf("la etapa %s trabaja sobre una historia: indica -historia", etapa)
	}
	if !EtapasDeHistoria[etapa] && historia != "" {
		return nil, fmt.Errorf("la etapa %s es de planeación: no va con -historia", etapa)
	}
	cat, err := LoadCatalog(pluginSkills, filepath.Join(runeDir, "skills"))
	if err != nil {
		return nil, err
	}
	stages := map[string][]string{}
	if data, err := os.ReadFile(filepath.Join(runeDir, "project.yaml")); err == nil {
		var errs []error
		stages, errs = StageSkills(data)
		if len(errs) > 0 {
			return nil, fmt.Errorf("project.yaml: %w", errors.Join(errs...))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	var epicSkills []string
	if historia != "" {
		if !ValidStoryID(historia) {
			return nil, fmt.Errorf("id de historia inválido %q", historia)
		}
		data, err := os.ReadFile(filepath.Join(runeDir, "stories.json"))
		if err != nil {
			return nil, err
		}
		stories, err := ParseStories(data)
		if err != nil {
			return nil, err
		}
		epica := ""
		for _, s := range stories {
			if s.ID == historia {
				epica = s.Epica
			}
		}
		if epica == "" {
			return nil, fmt.Errorf("la historia %s no está en stories.json", historia)
		}
		data, err = os.ReadFile(filepath.Join(runeDir, "epics", epica+".md"))
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer la épica %s: %w", epica, err)
		}
		e, err := ParseEpic(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", epica, err)
		}
		epicSkills = e.Skills
	}
	return SkillsFor(etapa, stages, epicSkills, cat)
}

package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// LoadSkillCatalog devuelve los nombres de las skills que una épica puede
// asignar: cada subcarpeta de dir con un SKILL.md, menos las skills de flujo
// (las que tienen disable-model-invocation: true, como status o feature).
// Una épica asigna conocimiento, no comandos.
func LoadSkillCatalog(dir string) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el catálogo de skills %s: %w", dir, err)
	}
	catalog := map[string]bool{}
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
			return nil, err
		}
		workflow, err := IsWorkflowSkill(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !workflow {
			catalog[e.Name()] = true
		}
	}
	return catalog, nil
}

// IsWorkflowSkill dice si una skill es un comando de flujo: solo se ejecuta
// cuando la persona la llama, nunca por decisión del modelo.
func IsWorkflowSkill(skillMD []byte) (bool, error) {
	fields, _, err := parseFrontmatter(skillMD)
	if err != nil {
		return false, err
	}
	return fields["disable-model-invocation"].Scalar == "true", nil
}

// HookNames es el catálogo de hooks de Runeforge: los nombres que acepta
// `rune hook` y el campo hooks de una épica.
var HookNames = []string{"guard-bash", "guard-edit", "format", "gate"}

// ValidateDir valida una carpeta .rune: sus épicas, su project.yaml y su
// stories.json, si existen. Devuelve todos los problemas encontrados.

func ValidateDir(dir, skillsDir string) []error {
	catalog, err := LoadSkillCatalog(skillsDir)
	if err != nil {
		return []error{err}
	}

	paths, err := filepath.Glob(filepath.Join(dir, "epics", "*.md"))
	if err != nil {
		return []error{err}
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return []error{fmt.Errorf("%s: no hay épicas en epics/", dir)}
	}

	var errs []error
	epics := map[string]bool{}
	for _, p := range paths {
		name := filepath.Base(p)
		data, err := os.ReadFile(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		e, err := ParseEpic(data)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		for _, verr := range e.Validate(catalog) {
			errs = append(errs, fmt.Errorf("%s: %w", name, verr))
		}
		for _, h := range e.Hooks {
			if !slices.Contains(HookNames, h) {
				errs = append(errs, fmt.Errorf("%s: hook desconocido %q (conocidos: %s)", name, h, strings.Join(HookNames, ", ")))
			}
		}
		if epics[e.ID] {
			errs = append(errs, fmt.Errorf("%s: la épica %s está repetida", name, e.ID))
		}
		epics[e.ID] = true
		if want := e.ID + ".md"; name != want {
			errs = append(errs, fmt.Errorf("%s: el archivo debería llamarse %s", name, want))
		}
	}

	if pdata, err := os.ReadFile(filepath.Join(dir, "project.yaml")); err == nil {
		_, perrs := ParseProject(pdata)
		for _, perr := range perrs {
			errs = append(errs, fmt.Errorf("project.yaml: %w", perr))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "stories.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		// Sin historias todavía: válido en las primeras etapas.
	case err != nil:
		errs = append(errs, err)
	default:
		stories, err := ParseStories(data)
		if err != nil {
			errs = append(errs, err)
			break
		}
		for _, verr := range ValidateStories(stories, epics) {
			errs = append(errs, fmt.Errorf("stories.json: %w", verr))
		}
	}
	return errs
}

func joinErrors(errs []error) error {
	return errors.Join(errs...)
}

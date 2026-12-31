package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// LoadSkillCatalog devuelve los nombres de las skills disponibles: cada
// subcarpeta de dir que tenga un SKILL.md.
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
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); err == nil {
			catalog[e.Name()] = true
		}
	}
	return catalog, nil
}

// ValidateDir valida una carpeta .runeforge: sus épicas en epics/*.md y, si
// existe, su stories.json. Devuelve todos los problemas encontrados.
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
		if epics[e.ID] {
			errs = append(errs, fmt.Errorf("%s: la épica %s está repetida", name, e.ID))
		}
		epics[e.ID] = true
		if want := e.ID + ".md"; name != want {
			errs = append(errs, fmt.Errorf("%s: el archivo debería llamarse %s", name, want))
		}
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

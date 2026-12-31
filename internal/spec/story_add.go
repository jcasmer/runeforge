package spec

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AddStories agrega historias nuevas a stories.json de dir. Es la forma
// prevista de que el planificador entregue sus historias: las escribe en un
// archivo aparte y rune las valida y las agrega, sin poder tocar las que ya
// existen. Las nuevas empiezan sin intentos ni estado, sus épicas tienen que
// existir en epics/ y sus ids no pueden estar ya en stories.json. Si
// stories.json no existe, lo crea.
func AddStories(dir string, data []byte) ([]Story, error) {
	added, err := ParseStories(data)
	if err != nil {
		return nil, fmt.Errorf("historias nuevas: %w", err)
	}
	if len(added) == 0 {
		return nil, errors.New("el archivo no trae historias")
	}
	var errs []error
	for _, s := range added {
		if s.Pasa || s.Intentos != 0 || s.Extra != 0 || s.Estado != "" {
			errs = append(errs, fmt.Errorf("%s: una historia nueva empieza en pasa false, sin intentos, sin extra y sin estado", s.ID))
		}
	}

	path := filepath.Join(dir, "stories.json")
	var existing []Story
	switch cur, err := os.ReadFile(path); {
	case err == nil:
		existing, err = ParseStories(cur)
		if err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	have := map[string]bool{}
	for _, s := range existing {
		have[s.ID] = true
	}
	for _, s := range added {
		if have[s.ID] {
			errs = append(errs, fmt.Errorf("%s ya está en stories.json: las historias que existen no se reemplazan", s.ID))
		}
	}

	epics, err := EpicIDs(dir)
	if err != nil {
		return nil, err
	}
	all := append(append([]Story{}, existing...), added...)
	errs = append(errs, ValidateStories(all, epics)...)
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	out, err := json.MarshalIndent(storiesFile{Historias: all}, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')
	if _, err := ParseStories(out); err != nil {
		return nil, err
	}
	return added, WriteFileAtomic(path, out, 0o644)
}

// EpicIDs devuelve los ids de las épicas de epics/, sacados del nombre de
// cada archivo (EP-01.md).
func EpicIDs(dir string) (map[string]bool, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "epics", "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	ids := map[string]bool{}
	for _, p := range paths {
		id := strings.TrimSuffix(filepath.Base(p), ".md")
		if ValidEpicID(id) {
			ids[id] = true
		}
	}
	return ids, nil
}

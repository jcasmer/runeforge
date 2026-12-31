package spec

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// ErrTopeIntentos indica que la historia ya usó todos sus intentos.
var ErrTopeIntentos = errors.New("la historia llegó al tope de intentos: necesita una decisión humana")

// MarkStory registra el resultado de un intento de la historia id en el
// archivo stories.json de path: suma un intento y fija pasa.
//
// Es la única forma prevista de cambiar pasa e intentos. Rechaza una historia
// inexistente, una que ya pasó y una que llegó al tope de intentos.
func MarkStory(path, id string, pasa bool) (Story, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Story{}, err
	}
	stories, err := ParseStories(data)
	if err != nil {
		return Story{}, err
	}

	idx := -1
	for i, s := range stories {
		if s.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Story{}, fmt.Errorf("la historia %s no existe en %s", id, path)
	}

	s := &stories[idx]
	switch {
	case s.Pasa:
		return Story{}, fmt.Errorf("la historia %s ya pasó; no se vuelve a marcar", id)
	case s.Estado != "":
		return Story{}, fmt.Errorf("la historia %s está en estado %q: una persona debe reactivarla", id, s.Estado)
	case s.Intentos >= s.Tope():
		return Story{}, fmt.Errorf("%s: %w", id, ErrTopeIntentos)
	}
	s.Intentos++
	s.Pasa = pasa

	out, err := json.MarshalIndent(storiesFile{Historias: stories}, "", "  ")
	if err != nil {
		return Story{}, err
	}
	out = append(out, '\n')

	// Se valida antes de escribir: el archivo nunca queda en un estado inválido.
	if _, err := ParseStories(out); err != nil {
		return Story{}, err
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return Story{}, err
	}
	return *s, nil
}

package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// MaxIntentos es el tope de intentos de una historia antes de pedir una
// decisión humana.
const MaxIntentos = 3

var storyID = regexp.MustCompile(`^(EP-\d{2,})-H\d+$`)

// Story es una historia de stories.json.
type Story struct {
	ID        string   `json:"id"`
	Epica     string   `json:"epica"`
	Titulo    string   `json:"titulo"`
	Criterios []string `json:"criterios"`
	Pasa      bool     `json:"pasa"`
	Intentos  int      `json:"intentos"`
}

type storiesFile struct {
	Historias []Story `json:"historias"`
}

// ParseStories lee stories.json y rechaza campos que el esquema no conoce.
func ParseStories(data []byte) ([]Story, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f storiesFile
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("stories.json inválido: %w", err)
	}
	if f.Historias == nil {
		return nil, fmt.Errorf("stories.json: falta \"historias\"")
	}
	return f.Historias, nil
}

// ValidateStories revisa las historias contra las épicas existentes.
func ValidateStories(stories []Story, epics map[string]bool) []error {
	var errs []error
	seen := map[string]bool{}
	for i, s := range stories {
		where := fmt.Sprintf("historia %d (%s)", i, s.ID)

		m := storyID.FindStringSubmatch(s.ID)
		switch {
		case m == nil:
			errs = append(errs, fmt.Errorf("%s: id debe tener la forma EP-01-H1", where))
		case m[1] != s.Epica:
			errs = append(errs, fmt.Errorf("%s: el id no corresponde a la épica %q", where, s.Epica))
		}
		if seen[s.ID] {
			errs = append(errs, fmt.Errorf("%s: id repetido", where))
		}
		seen[s.ID] = true

		if !epics[s.Epica] {
			errs = append(errs, fmt.Errorf("%s: la épica %q no existe", where, s.Epica))
		}
		if strings.TrimSpace(s.Titulo) == "" {
			errs = append(errs, fmt.Errorf("%s: titulo vacío", where))
		}
		if len(s.Criterios) == 0 {
			errs = append(errs, fmt.Errorf("%s: sin criterios, no hay forma de verificarla", where))
		}
		for j, c := range s.Criterios {
			if strings.TrimSpace(c) == "" {
				errs = append(errs, fmt.Errorf("%s: criterio %d vacío", where, j))
			}
		}
		if s.Intentos < 0 || s.Intentos > MaxIntentos {
			errs = append(errs, fmt.Errorf("%s: intentos %d fuera de 0 a %d", where, s.Intentos, MaxIntentos))
		}
	}
	return errs
}

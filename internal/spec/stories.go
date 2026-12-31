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

// ValidStoryID dice si id tiene la forma EP-01-H1. Quien arma rutas con el
// id lo revisa antes: un id con ../ no debe salir de .rune.
func ValidStoryID(id string) bool { return storyID.MatchString(id) }

// MaxExtra es cuántos intentos adicionales puede autorizar una persona.
const MaxExtra = 3

// Estados que una persona puede dar a una historia. Vacío es el flujo normal.
const (
	EstadoReplanear  = "replanear"
	EstadoDescartada = "descartada"
)

// Story es una historia de stories.json.
type Story struct {
	ID        string   `json:"id"`
	Epica     string   `json:"epica"`
	Titulo    string   `json:"titulo"`
	Criterios []string `json:"criterios"`
	Pasa      bool     `json:"pasa"`
	Intentos  int      `json:"intentos"`
	Extra     int      `json:"extra,omitempty"`  // intentos adicionales autorizados por una persona
	Estado    string   `json:"estado,omitempty"` // replanear, descartada o vacío
}

// Tope es cuántos intentos tiene la historia: los tres de siempre más los
// que una persona haya autorizado.
func (s Story) Tope() int { return MaxIntentos + s.Extra }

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
		if s.Extra < 0 || s.Extra > MaxExtra {
			errs = append(errs, fmt.Errorf("%s: extra %d fuera de 0 a %d", where, s.Extra, MaxExtra))
		}
		if s.Intentos < 0 || s.Intentos > s.Tope() {
			errs = append(errs, fmt.Errorf("%s: intentos %d fuera de 0 a %d", where, s.Intentos, s.Tope()))
		}
		if s.Estado != "" && s.Estado != EstadoReplanear && s.Estado != EstadoDescartada {
			errs = append(errs, fmt.Errorf("%s: estado %q desconocido", where, s.Estado))
		}
	}
	return errs
}

package spec

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Decisiones que una persona puede tomar sobre una historia.
const (
	DecisionOtroIntento = "otro-intento"
	DecisionReplanear   = "replanear"
	DecisionDescartar   = "descartar"
	DecisionReactivar   = "reactivar"
)

// Decisions es el catálogo de decisiones, en el orden en que se muestran.
var Decisions = []string{DecisionOtroIntento, DecisionReplanear, DecisionDescartar, DecisionReactivar}

// DecideStory aplica la decisión de una persona sobre la historia id. Exige
// un motivo: la decisión queda en el registro y alguien la leerá después.
//
//   - otro-intento: solo si la historia llegó a su tope sin pasar; suma un
//     intento autorizado, hasta MaxExtra.
//   - replanear y descartar: sacan del flujo una historia que no pasó.
//   - reactivar: devuelve al flujo una historia replaneada o descartada.
func DecideStory(path, id, decision, motivo string) (Story, error) {
	if strings.TrimSpace(motivo) == "" {
		return Story{}, fmt.Errorf("una decisión necesita un motivo")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Story{}, err
	}
	stories, err := ParseStories(data)
	if err != nil {
		return Story{}, err
	}
	idx := -1
	for i := range stories {
		if stories[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Story{}, fmt.Errorf("la historia %s no existe en %s", id, path)
	}

	s := &stories[idx]
	switch decision {
	case DecisionOtroIntento:
		switch {
		case s.Pasa:
			return Story{}, fmt.Errorf("la historia %s ya pasó", id)
		case s.Estado != "":
			return Story{}, fmt.Errorf("la historia %s está en estado %q: reactívala primero", id, s.Estado)
		case s.Intentos < s.Tope():
			return Story{}, fmt.Errorf("la historia %s todavía tiene intentos (%d de %d)", id, s.Intentos, s.Tope())
		case s.Extra >= MaxExtra:
			return Story{}, fmt.Errorf("la historia %s ya tiene %d intentos extra: hay que replanearla", id, MaxExtra)
		}
		s.Extra++
	case DecisionReplanear, DecisionDescartar:
		if s.Pasa {
			return Story{}, fmt.Errorf("la historia %s ya pasó", id)
		}
		s.Estado = EstadoReplanear
		if decision == DecisionDescartar {
			s.Estado = EstadoDescartada
		}
	case DecisionReactivar:
		if s.Estado == "" {
			return Story{}, fmt.Errorf("la historia %s ya está en el flujo", id)
		}
		s.Estado = ""
	default:
		return Story{}, fmt.Errorf("decisión desconocida %q (conocidas: %s)", decision, strings.Join(Decisions, ", "))
	}

	out, err := json.MarshalIndent(storiesFile{Historias: stories}, "", "  ")
	if err != nil {
		return Story{}, err
	}
	out = append(out, '\n')
	if _, err := ParseStories(out); err != nil {
		return Story{}, err
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return Story{}, err
	}
	return *s, nil
}

package spec

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// issueStorySection es el encabezado que GitHub genera para el campo "Id de
// la historia" de la plantilla .github/ISSUE_TEMPLATE/historia.yml.
const issueStorySection = "Id de la historia"

// StoryIDFromIssue saca el id de la historia del cuerpo de un issue creado
// con la plantilla. El texto del issue es de terceros: solo se acepta un id
// con el formato exacto, nada más.
func StoryIDFromIssue(body string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(body))
	inSection := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") {
			if inSection {
				break
			}
			inSection = strings.EqualFold(strings.TrimSpace(strings.TrimLeft(line, "#")), issueStorySection)
			continue
		}
		// GitHub deja comentarios HTML en algunos formularios: no son el id.
		if !inSection || line == "" || strings.HasPrefix(line, "<!--") {
			continue
		}
		id := strings.ToUpper(strings.Trim(line, "`*_ "))
		if !storyID.MatchString(id) {
			return "", fmt.Errorf("id de historia inválido %q: debe tener la forma EP-01-H1", line)
		}
		return id, nil
	}
	if inSection {
		return "", errors.New("el issue no indica el id de la historia")
	}
	return "", fmt.Errorf("el issue no tiene la sección %q: créalo con la plantilla de historia", issueStorySection)
}

// StoryIDFromBranch saca el id de una rama feat/<id en minúsculas>, la que
// crea /rune:historia.
func StoryIDFromBranch(branch string) (string, error) {
	rest, ok := strings.CutPrefix(branch, "feat/")
	id := strings.ToUpper(rest)
	if !ok || !storyID.MatchString(id) {
		return "", fmt.Errorf("la rama %q no es de una historia: se esperaba feat/ep-01-h1", branch)
	}
	return id, nil
}

// StoryState resume en qué punto está una historia.
type StoryState int

// Estados de una historia, en el orden en que suelen ocurrir.
const (
	StoryPending   StoryState = iota // le quedan intentos
	StoryPassed                      // pasó
	StoryExhausted                   // llegó al tope sin pasar
	StoryReplan                      // una persona la devolvió al planificador
	StoryDiscarded                   // una persona la descartó
)

// StoryStatus lee stories.json y dice en qué estado está la historia id.
func StoryStatus(path, id string) (Story, StoryState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Story{}, 0, err
	}
	stories, err := ParseStories(data)
	if err != nil {
		return Story{}, 0, err
	}
	for _, s := range stories {
		if s.ID != id {
			continue
		}
		switch {
		case s.Pasa:
			return s, StoryPassed, nil
		case s.Estado == EstadoReplanear:
			return s, StoryReplan, nil
		case s.Estado == EstadoDescartada:
			return s, StoryDiscarded, nil
		case s.Intentos >= s.Tope():
			return s, StoryExhausted, nil
		default:
			return s, StoryPending, nil
		}
	}
	return Story{}, 0, fmt.Errorf("la historia %s no existe en %s", id, path)
}

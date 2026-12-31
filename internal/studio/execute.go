package studio

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jcasmer/runeforge/internal/spec"
)

// execute abre una terminal con Claude Code corriendo /rune:historia o
// /rune:epica. Es una acción de una persona: la terminal queda a la vista y
// Claude Code sigue pidiendo permiso para cada comando, como si lo hubiera
// escrito ella. Solo se ofrece con el plan aprobado: el PRD y la
// arquitectura de la base o del incremento de la historia.
func (s Server) execute(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	if s.Run == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "este panel no puede abrir una terminal"})
		return
	}
	var req struct {
		Historia string `json:"historia"`
		Epica    string `json:"epica"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	prompt, err := s.executePrompt(req.Historia, req.Epica)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err := s.Run(prompt); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": fmt.Sprintf("Se abrió una terminal con Claude Code: %s", prompt)})
}

// executePrompt revisa que se pueda ejecutar y arma el comando.
func (s Server) executePrompt(historia, epica string) (string, error) {
	if (historia == "") == (epica == "") {
		return "", errors.New("indica una historia o una épica")
	}
	data, err := os.ReadFile(filepath.Join(s.RuneDir, "stories.json"))
	if err != nil {
		return "", errors.New("todavía no hay historias: corre /rune:feature")
	}
	stories, err := spec.ParseStories(data)
	if err != nil {
		return "", err
	}
	pending := func(st spec.Story) bool { return !st.Pasa && st.Estado == "" && st.Intentos < st.Tope() }
	if historia != "" {
		if !spec.ValidStoryID(historia) {
			return "", fmt.Errorf("id de historia inválido %q", historia)
		}
		for _, st := range stories {
			if st.ID == historia {
				if !pending(st) {
					return "", fmt.Errorf("%s no está pendiente: ya pasó, tiene una decisión o llegó al tope", historia)
				}
				// El plan de su incremento (o de la base) tiene que estar
				// aprobado.
				if err := spec.StoryPlanReady(s.RuneDir, historia); err != nil {
					return "", err
				}
				return "/rune:historia " + historia, nil
			}
		}
		return "", fmt.Errorf("la historia %s no está en stories.json", historia)
	}
	if !spec.ValidEpicID(epica) {
		return "", fmt.Errorf("id de épica inválido %q", epica)
	}
	for _, st := range stories {
		if st.Epica == epica && pending(st) {
			feature, err := spec.EpicFeature(s.RuneDir, epica)
			if err != nil {
				return "", err
			}
			if err := spec.PlanReady(s.RuneDir, feature); err != nil {
				return "", err
			}
			return "/rune:epica " + epica, nil
		}
	}
	return "", fmt.Errorf("la épica %s no tiene historias pendientes", epica)
}

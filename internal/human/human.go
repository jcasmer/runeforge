// Package human reúne las acciones que solo toma una persona: aprobar una
// etapa de la planeación y decidir sobre una historia. Las usan la CLI y
// Runeforge Studio, así que las dos dejan el mismo rastro.
//
// Dentro de Claude Code, guard-bash bloquea los comandos que llegan aquí: un
// agente no se aprueba a sí mismo ni se da más intentos.
package human

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

// Who devuelve el nombre de quien actúa: user.name de git en root o, si no
// hay, el usuario del sistema.
func Who(root string) string {
	if out, err := exec.Command("git", "-C", root, "config", "user.name").Output(); err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return name
		}
	}
	for _, v := range []string{"USER", "USERNAME"} {
		if name := os.Getenv(v); name != "" {
			return name
		}
	}
	return "desconocido"
}

// Approve aprueba la versión actual del documento de una etapa.
func Approve(runeDir, etapa, por, nota string) (spec.Approval, error) {
	return spec.Approve(runeDir, etapa, por, nota, time.Now())
}

// Decide aplica la decisión sobre una historia y la deja en su registro.
func Decide(runeDir, id, decision, motivo, por string) (spec.Story, error) {
	s, err := spec.DecideStory(filepath.Join(runeDir, "stories.json"), id, decision, motivo)
	if err != nil {
		return spec.Story{}, err
	}
	// La decisión ya quedó en stories.json; el registro la explica. Un error
	// al escribirlo no deshace la decisión.
	_ = runlog.Append(runeDir, runlog.Event{Historia: id, Tipo: runlog.TipoDecision, Decision: decision, Motivo: strings.TrimSpace(motivo), Por: por})
	return s, nil
}

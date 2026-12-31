package hook

import (
	"fmt"
	"strings"

	"github.com/jcasmer/runeforge/internal/spec"
)

// maxOutput limita cuánto de la salida de un comando fallido recibe el
// agente: lo último es lo que explica el fallo.
const maxOutput = 3000

// Gate corre los controles del proyecto antes de que el desarrollador
// termine: test, lint y coverage, en ese orden. Bloquea con la salida del
// primero que falle.
//
// Si stopHookActive es true, el desarrollador ya está reintentando por un
// bloqueo anterior: Gate lo deja terminar para no gastar turnos en un ciclo.
// El orquestador vuelve a correr las pruebas y cuenta el intento.
func Gate(root string, p *spec.Project, stopHookActive bool, run func(dir, command string) (string, error)) Decision {
	if p == nil || stopHookActive {
		return allow()
	}
	checks := []struct{ name, cmd string }{
		{"test", p.Test},
		{"lint", p.Lint},
		{"coverage", p.Coverage},
	}
	for _, c := range checks {
		if c.cmd == "" {
			continue
		}
		out, err := run(root, c.cmd)
		if err != nil {
			return blockf("Runeforge no te deja terminar: falló %q (%s).\n\n%s\n\nCorrige el código y vuelve a correrlo. No modifiques las pruebas de QA.", c.cmd, c.name, tail(out, maxOutput))
		}
	}
	return allow()
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return fmt.Sprintf("[…]\n%s", s[len(s)-n:])
}

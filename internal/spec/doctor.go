package spec

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Check es el resultado de una comprobación de rune doctor.
type Check struct {
	Name string
	OK   bool
	Info string
}

// Doctor comprueba que el proyecto en root esté listo para el flujo: que sea
// un repo git, que .rune/project.yaml sea válido y que cada herramienta
// declarada esté instalada. lookPath permite reemplazar exec.LookPath en las
// pruebas.
func Doctor(root string, lookPath func(string) (string, error)) []Check {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	var checks []Check

	gitDir := filepath.Join(root, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		checks = append(checks, Check{"repositorio git", true, root})
	} else {
		checks = append(checks, Check{"repositorio git", false, "no es un repo git: ejecuta git init"})
	}

	path := filepath.Join(root, ".rune", "project.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		checks = append(checks, Check{"project.yaml", false, "no existe: ejecuta rune init"})
		return checks
	}
	p, errs := ParseProject(data)
	if len(errs) > 0 {
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		checks = append(checks, Check{"project.yaml", false, strings.Join(msgs, "; ")})
		return checks
	}
	checks = append(checks, Check{"project.yaml", true, "válido"})

	for _, tool := range p.Herramientas {
		if found, err := lookPath(tool); err == nil {
			checks = append(checks, Check{tool, true, found})
		} else {
			checks = append(checks, Check{tool, false, "no está instalado o no está en el PATH"})
		}
	}
	// El CLI de cada agente que project.yaml declara. El agente por defecto
	// no se revisa: es el que corre el flujo, y en un workflow puede no
	// estar en el PATH.
	seen := map[string]bool{}
	declared := []string{p.Agente}
	for _, etapa := range Etapas {
		declared = append(declared, p.AgentesEtapa[etapa])
	}
	for _, a := range declared {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		cli := AgentCLI[a]
		name := "agente " + a
		if found, err := lookPath(cli); err == nil {
			checks = append(checks, Check{name, true, found})
		} else {
			checks = append(checks, Check{name, false, cli + " no está instalado o no está en el PATH"})
		}
	}
	return checks
}

// AllOK dice si todas las comprobaciones pasaron.
func AllOK(checks []Check) bool {
	for _, c := range checks {
		if !c.OK {
			return false
		}
	}
	return true
}

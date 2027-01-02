package spec

import (
	"fmt"
	"sort"
	"strings"
)

// Project es la configuración de un proyecto en .rune/project.yaml: los
// comandos que el flujo ejecuta y lo que necesita instalado.
type Project struct {
	Test            string   // comando de pruebas; obligatorio
	Lint            string   // comando de lint; opcional
	Format          string   // comando de formato; opcional, {archivo} se reemplaza por la ruta
	Coverage        string   // comando de cobertura; opcional, su código de salida decide
	Herramientas    []string // ejecutables que deben estar instalados
	Pruebas         []string // patrones de los archivos de prueba
	RamasProtegidas []string // ramas donde nadie hace push directo
	// Skills por etapa (skills_<etapa>), además de las de la épica en las
	// etapas de historia. Opcional.
	Skills map[string][]string
	// Fuentes que junta la etapa de recolección: rutas de archivos o
	// carpetas, o mcp:<conector> para un conector. Opcional.
	Fuentes []string
	// Agente corre las etapas sin agente propio (agente); AgentesEtapa, el
	// de cada etapa que lo declara (agente_<etapa>). Opcionales: usa
	// AgentFor para saber cuál corre una etapa.
	Agente       string
	AgentesEtapa map[string]string
}

var projectKeys = map[string]bool{
	"test": true, "lint": true, "format": true, "coverage": true,
	"herramientas": true, "pruebas": true, "ramas_protegidas": true, "fuentes": true,
}

// ParseProject lee y valida project.yaml. Devuelve todos los problemas.
func ParseProject(data []byte) (Project, []error) {
	fields, err := ParseFlatYAML(data)
	if err != nil {
		return Project{}, []error{err}
	}

	var errs []error
	var unknown []string
	for k := range fields {
		if !projectKeys[k] && !isStageKey(k) && !isAgentKey(k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		errs = append(errs, fmt.Errorf("claves desconocidas: %v", unknown))
	}

	var p Project
	scalar := func(key string, required bool) string {
		f, ok := fields[key]
		switch {
		case !ok && required:
			errs = append(errs, fmt.Errorf("falta %q", key))
		case ok && f.IsList:
			errs = append(errs, fmt.Errorf("%q debe ser un texto, no una lista", key))
		case ok && required && strings.TrimSpace(f.Scalar) == "":
			errs = append(errs, fmt.Errorf("%q está vacío", key))
		}
		return strings.TrimSpace(f.Scalar)
	}
	list := func(key string) []string {
		f, ok := fields[key]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("falta %q", key))
		case !f.IsList:
			errs = append(errs, fmt.Errorf("%q debe ser una lista", key))
		case len(f.List) == 0:
			errs = append(errs, fmt.Errorf("%q está vacía", key))
		}
		return f.List
	}

	p.Test = scalar("test", true)
	p.Lint = scalar("lint", false)
	p.Format = scalar("format", false)
	p.Coverage = scalar("coverage", false)
	p.Herramientas = list("herramientas")
	p.Pruebas = list("pruebas")
	p.RamasProtegidas = list("ramas_protegidas")

	if f, ok := fields["fuentes"]; ok {
		if !f.IsList {
			errs = append(errs, fmt.Errorf("\"fuentes\" debe ser una lista, como [docs/, mcp:google-drive]"))
		}
		for _, src := range f.List {
			if err := validSource(src); err != nil {
				errs = append(errs, err)
			}
		}
		p.Fuentes = f.List
	}

	stages, serrs := parseStageSkills(fields)
	p.Skills = stages
	errs = append(errs, serrs...)

	def, agents, aerrs := parseAgents(fields)
	p.Agente, p.AgentesEtapa = def, agents
	errs = append(errs, aerrs...)

	if p.Format != "" && !strings.Contains(p.Format, "{archivo}") {
		errs = append(errs, fmt.Errorf("\"format\" debe incluir {archivo}, que se reemplaza por la ruta editada"))
	}
	return p, errs
}

// validSource revisa una entrada de fuentes: una ruta o mcp:<conector>.
func validSource(src string) error {
	switch {
	case strings.TrimSpace(src) == "":
		return fmt.Errorf("\"fuentes\" tiene una entrada vacía")
	case strings.HasPrefix(src, "mcp:") && !sourceID.MatchString(strings.TrimPrefix(src, "mcp:")):
		return fmt.Errorf("fuente %q: el conector va como mcp:<nombre>, en minúsculas, como mcp:google-drive", src)
	}
	return nil
}

// ProjectSources lee solo las fuentes de project.yaml, aunque el resto esté
// incompleto: la recolección es lo primero de la planeación.
func ProjectSources(data []byte) ([]string, error) {
	fields, err := ParseFlatYAML(data)
	if err != nil {
		return nil, err
	}
	f, ok := fields["fuentes"]
	if !ok {
		return nil, nil
	}
	if !f.IsList {
		return nil, fmt.Errorf("\"fuentes\" debe ser una lista")
	}
	for _, src := range f.List {
		if err := validSource(src); err != nil {
			return nil, err
		}
	}
	return f.List, nil
}

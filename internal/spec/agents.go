package spec

import (
	"fmt"
	"sort"
	"strings"
)

// Agentes son los agentes que pueden correr una etapa del flujo.
var Agentes = []string{"claude", "gemini", "codex", "antigravity"}

// AgentCLI es el ejecutable de cada agente.
var AgentCLI = map[string]string{"claude": "claude", "gemini": "gemini", "codex": "codex", "antigravity": "agy"}

// AgenteDefault corre las etapas que project.yaml no asigna a otro.
const AgenteDefault = "claude"

// ValidAgente dice si nombre es uno de Agentes.
func ValidAgente(nombre string) bool {
	for _, a := range Agentes {
		if a == nombre {
			return true
		}
	}
	return false
}

// agentKey es la clave de project.yaml para el agente de una etapa:
// agente_<etapa>, con guion bajo en lugar de guion (agente_tech_lead).
func agentKey(etapa string) string { return "agente_" + strings.ReplaceAll(etapa, "-", "_") }

// isAgentKey dice si una clave de project.yaml elige un agente.
func isAgentKey(k string) bool { return k == "agente" || strings.HasPrefix(k, "agente_") }

// parseAgents lee agente (el del proyecto) y agente_<etapa> (el de una
// etapa). Son opcionales: sin ninguno, todo corre con AgenteDefault.
func parseAgents(fields map[string]Field) (string, map[string]string, []error) {
	var errs []error
	byKey := map[string]string{}
	for _, e := range Etapas {
		byKey[agentKey(e)] = e
	}
	value := func(k string) string {
		f := fields[k]
		v := strings.TrimSpace(f.Scalar)
		switch {
		case f.IsList:
			errs = append(errs, fmt.Errorf("%q debe ser un texto, no una lista", k))
			return ""
		case !ValidAgente(v):
			errs = append(errs, fmt.Errorf("%s: agente desconocido %q (válidos: %s)", k, v, strings.Join(Agentes, ", ")))
			return ""
		}
		return v
	}
	def := ""
	if _, ok := fields["agente"]; ok {
		def = value("agente")
	}
	var keys []string
	for k := range fields {
		if strings.HasPrefix(k, "agente_") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	stages := map[string]string{}
	for _, k := range keys {
		etapa, ok := byKey[k]
		if !ok {
			var valid []string
			for _, e := range Etapas {
				valid = append(valid, agentKey(e))
			}
			errs = append(errs, fmt.Errorf("etapa desconocida %q (válidas: %s)", k, strings.Join(valid, ", ")))
			continue
		}
		if v := value(k); v != "" {
			stages[etapa] = v
		}
	}
	return def, stages, errs
}

// AgentFor devuelve el agente que corre una etapa: el de agente_<etapa>, si
// no el de agente, y si no AgenteDefault.
func (p Project) AgentFor(etapa string) string {
	if a := p.AgentesEtapa[etapa]; a != "" {
		return a
	}
	if p.Agente != "" {
		return p.Agente
	}
	return AgenteDefault
}

// AgentWarnings avisa de combinaciones que no rompen nada pero debilitan el
// flujo: un tech lead del mismo agente que el desarrollador revisa con los
// mismos puntos ciegos que tuvo quien escribió el código.
func (p Project) AgentWarnings() []string {
	var out []string
	if dev, tl := p.AgentFor("desarrollador"), p.AgentFor("tech-lead"); dev == tl && len(p.AgentesEtapa)+len(p.Agente) > 0 {
		out = append(out, fmt.Sprintf("el tech lead y el desarrollador son el mismo agente (%s): la revisión es más independiente con agentes distintos", dev))
	}
	return out
}

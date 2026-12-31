package runlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// StoryReport resume el registro de una historia.
type StoryReport struct {
	Historia   string         `json:"historia"`
	Intentos   int            `json:"intentos"`
	Pasa       bool           `json:"pasa"`
	Bloqueos   map[string]int `json:"bloqueos"`
	Gates      int            `json:"gates"`
	Decisiones int            `json:"decisiones"`
	Corridas   int            `json:"corridas"`
	CostoUSD   float64        `json:"costo_usd"`
	DuracionMS int64          `json:"duracion_ms"`
	Turnos     int            `json:"turnos"`
	// Skills que recibió cada etapa en la última vez que corrió.
	Skills map[string][]string `json:"skills,omitempty"`
}

// Report es el resumen de todo el registro.
type Report struct {
	Historias []StoryReport  `json:"historias"`
	General   map[string]int `json:"bloqueos_generales"`
	Total     StoryReport    `json:"total"`
	Pasaron   int            `json:"historias_pasadas"`
	// Skills que recibió cada etapa de la planeación.
	Planeacion map[string][]string `json:"skills_planeacion,omitempty"`
}

// Summarize agrupa los eventos por historia.
func Summarize(events []Event) Report {
	by := map[string]*StoryReport{}
	general := map[string]int{}
	planeacion := map[string][]string{}
	get := func(id string) *StoryReport {
		r, ok := by[id]
		if !ok {
			r = &StoryReport{Historia: id, Bloqueos: map[string]int{}}
			by[id] = r
		}
		return r
	}

	for _, e := range events {
		if e.Historia == "" {
			if e.Tipo == TipoSkills {
				planeacion[e.Etapa] = e.Skills
			}
			if e.Tipo == TipoBloqueo || e.Tipo == TipoGate {
				general[e.Hook]++
			}
			continue
		}
		r := get(e.Historia)
		switch e.Tipo {
		case TipoIntento:
			if e.Intento > r.Intentos {
				r.Intentos = e.Intento
			}
			r.Pasa = r.Pasa || (e.Pasa != nil && *e.Pasa)
		case TipoBloqueo:
			r.Bloqueos[e.Hook]++
		case TipoGate:
			r.Gates++
		case TipoDecision:
			r.Decisiones++
		case TipoSkills:
			if r.Skills == nil {
				r.Skills = map[string][]string{}
			}
			r.Skills[e.Etapa] = e.Skills
		case TipoCorrida:
			r.Corridas++
			r.CostoUSD += e.CostoUSD
			r.DuracionMS += e.DuracionMS
			r.Turnos += e.Turnos
		}
	}

	// Historias va siempre como lista, también vacía: el panel la recorre y
	// un null lo deja en blanco.
	rep := Report{Historias: []StoryReport{}, General: general, Total: StoryReport{Historia: "total", Bloqueos: map[string]int{}}}
	for _, r := range by {
		rep.Historias = append(rep.Historias, *r)
		rep.Total.Intentos += r.Intentos
		rep.Total.Gates += r.Gates
		rep.Total.Decisiones += r.Decisiones
		rep.Total.Corridas += r.Corridas
		rep.Total.CostoUSD += r.CostoUSD
		rep.Total.DuracionMS += r.DuracionMS
		rep.Total.Turnos += r.Turnos
		for h, n := range r.Bloqueos {
			rep.Total.Bloqueos[h] += n
		}
		if r.Pasa {
			rep.Pasaron++
		}
	}
	for h, n := range general {
		rep.Total.Bloqueos[h] += n
	}
	if len(planeacion) > 0 {
		rep.Planeacion = planeacion
	}
	sort.Slice(rep.Historias, func(i, j int) bool { return rep.Historias[i].Historia < rep.Historias[j].Historia })
	return rep
}

// Markdown escribe el reporte como tabla.
func (r Report) Markdown() string {
	if len(r.Historias) == 0 && len(r.General) == 0 && len(r.Planeacion) == 0 {
		return "No hay registros todavía. Se crean al correr /rune:historia.\n"
	}
	var b strings.Builder
	b.WriteString("| Historia | Pasó | Intentos | Bloqueos | Gate | Corridas | Costo | Duración | Turnos |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	row := func(s StoryReport, pasa string) {
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %d | %d | %s | %s | %d |\n",
			s.Historia, pasa, s.Intentos, bloqueos(s.Bloqueos), s.Gates, s.Corridas,
			fmt.Sprintf("US$ %.2f", s.CostoUSD), duracion(s.DuracionMS), s.Turnos)
	}
	for _, s := range r.Historias {
		pasa := "no"
		if s.Pasa {
			pasa = "sí"
		}
		row(s, pasa)
	}
	row(r.Total, fmt.Sprintf("%d de %d", r.Pasaron, len(r.Historias)))
	if len(r.General) > 0 {
		fmt.Fprintf(&b, "\nBloqueos fuera de una historia: %s\n", bloqueos(r.General))
	}
	var lines []string
	if len(r.Planeacion) > 0 {
		lines = append(lines, "- Planeación: "+skillsText(r.Planeacion))
	}
	for _, s := range r.Historias {
		if len(s.Skills) > 0 {
			lines = append(lines, "- "+s.Historia+": "+skillsText(s.Skills))
		}
	}
	if len(lines) > 0 {
		b.WriteString("\nSkills por etapa:\n" + strings.Join(lines, "\n") + "\n")
	}
	return b.String()
}

// JSON escribe el reporte para el dashboard.
func (r Report) JSON() ([]byte, error) {
	if r.Historias == nil {
		r.Historias = []StoryReport{}
	}
	return json.MarshalIndent(r, "", "  ")
}

// skillsText escribe las skills por etapa en una línea, con las etapas
// ordenadas: "planificador (crear-epicas), qa (go-testing)".
func skillsText(m map[string][]string) string {
	etapas := make([]string, 0, len(m))
	for e := range m {
		etapas = append(etapas, e)
	}
	sort.Strings(etapas)
	parts := make([]string, len(etapas))
	for i, e := range etapas {
		list := "ninguna"
		if len(m[e]) > 0 {
			list = strings.Join(m[e], ", ")
		}
		parts[i] = fmt.Sprintf("%s (%s)", e, list)
	}
	return strings.Join(parts, "; ")
}

func bloqueos(m map[string]int) string {
	if len(m) == 0 {
		return "0"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s: %d", k, m[k])
	}
	return strings.Join(parts, ", ")
}

func duracion(ms int64) string {
	if ms == 0 {
		return "-"
	}
	return (time.Duration(ms) * time.Millisecond).Round(time.Second).String()
}

// CorridaFromExecution arma un evento corrida a partir del archivo de
// ejecución de claude-code-action: una lista JSON de mensajes cuyo mensaje
// "result" trae costo, duración y turnos.
func CorridaFromExecution(historia string, data []byte) (Event, error) {
	var messages []map[string]any
	if err := json.Unmarshal(data, &messages); err != nil {
		return Event{}, fmt.Errorf("archivo de ejecución inválido: %w", err)
	}
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m["type"] != "result" {
			continue
		}
		e := Event{Historia: historia, Tipo: TipoCorrida}
		if v, ok := m["total_cost_usd"].(float64); ok {
			e.CostoUSD = v
		}
		if v, ok := m["duration_ms"].(float64); ok {
			e.DuracionMS = int64(v)
		}
		if v, ok := m["num_turns"].(float64); ok {
			e.Turnos = int(v)
		}
		return e, nil
	}
	return Event{}, errors.New("el archivo de ejecución no tiene un mensaje result")
}

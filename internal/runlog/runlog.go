// Package runlog guarda el registro de cada corrida de Runeforge: un archivo
// JSONL por historia en .rune/runs/, con una línea por evento.
//
// El registro lo escribe rune, nunca el agente: los hooks impiden editarlo.
// Un archivo por historia evita conflictos cuando dos historias avanzan en
// ramas distintas.
package runlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Tipos de evento.
const (
	TipoIntento      = "intento"      // rune story mark
	TipoBloqueo      = "bloqueo"      // un hook bloqueó una acción
	TipoGate         = "gate"         // gate no dejó terminar al desarrollador
	TipoCorrida      = "corrida"      // una corrida del agente, con costo y duración
	TipoDecision     = "decision"     // una persona decidió sobre la historia
	TipoCheckpoint   = "checkpoint"   // un punto al que se puede volver
	TipoRestauracion = "restauracion" // una persona volvió a un checkpoint
	TipoSkills       = "skills"       // las skills que recibió una etapa
	TipoAgente       = "agente"       // el agente que corrió una etapa (rune run)
)

// General es el archivo de los eventos que no son de una historia.
const General = "general"

// Dir es la carpeta del registro dentro de .rune.
const Dir = "runs"

// Event es una línea del registro.
type Event struct {
	Fecha      time.Time `json:"fecha"`
	Historia   string    `json:"historia,omitempty"`
	Tipo       string    `json:"tipo"`
	Pasa       *bool     `json:"pasa,omitempty"`
	Intento    int       `json:"intento,omitempty"`
	Hook       string    `json:"hook,omitempty"`
	Motivo     string    `json:"motivo,omitempty"`
	CostoUSD   float64   `json:"costo_usd,omitempty"`
	DuracionMS int64     `json:"duracion_ms,omitempty"`
	Turnos     int       `json:"turnos,omitempty"`
	Decision   string    `json:"decision,omitempty"`
	Por        string    `json:"por,omitempty"`
	Nombre     string    `json:"nombre,omitempty"` // nombre del checkpoint
	Commit     string    `json:"commit,omitempty"` // commit del checkpoint
	Etapa      string    `json:"etapa,omitempty"`  // etapa que recibió las skills
	Skills     []string  `json:"skills,omitempty"` // skills de la etapa
	Agente     string    `json:"agente,omitempty"` // agente que corrió la etapa
}

var tipos = map[string]bool{TipoIntento: true, TipoBloqueo: true, TipoGate: true, TipoCorrida: true, TipoDecision: true, TipoCheckpoint: true, TipoRestauracion: true, TipoSkills: true, TipoAgente: true}

var (
	checkpointName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	commitSHA      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	skillName      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

// ValidCheckpointName dice si nombre sirve para un checkpoint: minúsculas,
// números y guiones, como pruebas o intento-2.
func ValidCheckpointName(nombre string) bool { return checkpointName.MatchString(nombre) }

// Validate revisa que el evento tenga lo que su tipo exige.
func (e Event) Validate() error {
	switch {
	case e.Fecha.IsZero():
		return errors.New("falta la fecha")
	case !tipos[e.Tipo]:
		return fmt.Errorf("tipo de evento desconocido %q", e.Tipo)
	case e.Tipo == TipoIntento && (e.Pasa == nil || e.Intento < 1):
		return errors.New("un intento necesita pasa e intento")
	case (e.Tipo == TipoBloqueo || e.Tipo == TipoGate) && e.Hook == "":
		return errors.New("un bloqueo necesita el hook")
	case e.Tipo == TipoDecision && (e.Decision == "" || e.Motivo == "" || e.Por == ""):
		return errors.New("una decisión necesita la decisión, el motivo y quién la tomó")
	case (e.Tipo == TipoCheckpoint || e.Tipo == TipoRestauracion) && (!checkpointName.MatchString(e.Nombre) || !commitSHA.MatchString(e.Commit)):
		return errors.New("un checkpoint necesita un nombre válido y el commit completo")
	case e.Tipo == TipoRestauracion && (e.Motivo == "" || e.Por == ""):
		return errors.New("volver a un checkpoint necesita el motivo y quién lo hizo")
	case e.Tipo == TipoSkills && !etapas[e.Etapa]:
		return fmt.Errorf("etapa desconocida %q", e.Etapa)
	case e.Tipo == TipoSkills && !validSkills(e.Skills):
		return errors.New("nombre de skill inválido")
	case e.Tipo == TipoAgente && (!etapas[e.Etapa] || !agentes[e.Agente]):
		return fmt.Errorf("un evento de agente necesita una etapa y un agente válidos (%q, %q)", e.Etapa, e.Agente)
	case e.CostoUSD < 0 || e.DuracionMS < 0 || e.Turnos < 0:
		return errors.New("costo, duración y turnos no pueden ser negativos")
	}
	return nil
}

// etapas son las etapas que pueden recibir skills. Es la misma lista que
// spec.Etapas (una prueba lo revisa); se repite para no acoplar paquetes.
var etapas = map[string]bool{"analista": true, "ba": true, "arquitecto": true, "planificador": true, "qa": true, "desarrollador": true, "tech-lead": true}

// agentes son los agentes que pueden correr una etapa. Es la misma lista que
// spec.Agentes (una prueba lo revisa).
var agentes = map[string]bool{"claude": true, "gemini": true, "codex": true, "antigravity": true}

func validSkills(skills []string) bool {
	for _, s := range skills {
		if !skillName.MatchString(s) {
			return false
		}
	}
	return true
}

// maxMotivo limita el motivo de un bloqueo: el registro se guarda en el repo
// y no debe crecer con salidas largas.
const maxMotivo = 200

// Append agrega un evento al archivo de su historia dentro de runeDir
// (normalmente .rune). Crea la carpeta si hace falta.
func Append(runeDir string, e Event) error {
	if e.Fecha.IsZero() {
		e.Fecha = time.Now().UTC()
	}
	// Se recorta por runas: cortar por bytes puede partir una tilde.
	if r := []rune(e.Motivo); len(r) > maxMotivo {
		e.Motivo = string(r[:maxMotivo]) + "…"
	}
	if err := e.Validate(); err != nil {
		return err
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}

	name := e.Historia
	if name == "" {
		name = General
	}
	dir := filepath.Join(runeDir, Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, name+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Parse lee un archivo de registro. Rechaza campos fuera del esquema y
// eventos inválidos, con el número de línea.
func Parse(data []byte) ([]Event, error) {
	var events []Event
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		var e Event
		if err := dec.Decode(&e); err != nil {
			return nil, fmt.Errorf("línea %d: %w", n, err)
		}
		if err := e.Validate(); err != nil {
			return nil, fmt.Errorf("línea %d: %w", n, err)
		}
		events = append(events, e)
	}
	return events, sc.Err()
}

// Load lee todos los archivos de runeDir/runs. Sin carpeta, no hay eventos.
func Load(runeDir string) ([]Event, error) {
	paths, err := filepath.Glob(filepath.Join(runeDir, Dir, "*.jsonl"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var all []Event
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		events, err := Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		all = append(all, events...)
	}
	return all, nil
}

// IsLogPath dice si una ruta es un archivo del registro (.rune/runs/...).
// Los hooks la usan para impedir que un agente lo edite.
func IsLogPath(path string) bool {
	p := strings.ToLower(strings.ReplaceAll(path, `\`, "/"))
	return strings.Contains(p, "/.rune/"+Dir+"/") || strings.HasPrefix(p, ".rune/"+Dir+"/")
}

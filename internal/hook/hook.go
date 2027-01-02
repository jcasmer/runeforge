// Package hook implementa los hooks de Runeforge para Claude Code: controles
// que se cumplen siempre, sin depender del criterio del modelo.
//
// Claude Code pasa un JSON por stdin. Para bloquear una herramienta, el hook
// sale con código 2 y explica el motivo en stderr; Claude recibe ese motivo.
//
// Los hooks evitan errores de un agente; no son una defensa contra alguien
// que quiera saltárselos. Eso lo cubren las ramas protegidas y la revisión
// humana del PR.
package hook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

// Input son los campos del JSON de Claude Code que usan estos hooks.
type Input struct {
	HookEventName  string    `json:"hook_event_name"`
	ToolName       string    `json:"tool_name"`
	ToolInput      ToolInput `json:"tool_input"`
	Cwd            string    `json:"cwd"`
	AgentType      string    `json:"agent_type"`
	StopHookActive bool      `json:"stop_hook_active"`
}

// ToolInput reúne los campos de entrada de Bash, Edit, MultiEdit, Write y
// NotebookEdit.
type ToolInput struct {
	Command      string `json:"command"`
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Content      string `json:"content"`
	NewString    string `json:"new_string"`
	NewSource    string `json:"new_source"`
	Edits        []struct {
		NewString string `json:"new_string"`
	} `json:"edits"`
}

// Text devuelve el texto nuevo que la herramienta va a escribir.
func (t ToolInput) Text() string {
	parts := []string{t.Content, t.NewString, t.NewSource}
	for _, e := range t.Edits {
		parts = append(parts, e.NewString)
	}
	return strings.Join(parts, "\n")
}

// Path devuelve el archivo que toca la herramienta, si toca alguno.
func (t ToolInput) Path() string {
	if t.FilePath != "" {
		return t.FilePath
	}
	return t.NotebookPath
}

// Decision es el resultado de un guardia.
type Decision struct {
	Block  bool
	Reason string
}

func allow() Decision                    { return Decision{} }
func block(reason string) Decision       { return Decision{Block: true, Reason: reason} }
func blockf(f string, a ...any) Decision { return block(fmt.Sprintf(f, a...)) }

// Env es lo que los hooks necesitan del sistema. Se inyecta para probarlos
// sin git ni formateadores reales.
type Env struct {
	CurrentBranch func(dir string) string
	Run           func(dir string, argv []string) error
	Shell         func(dir, command string) (string, error)
	// NoPush bloquea cualquier git push del agente. Los workflows de
	// GitHub lo activan con RUNE_NO_PUSH=1.
	NoPush bool
	// Rol es el rol que corre, si el JSON del agente no lo trae (Gemini CLI
	// y Codex no lo mandan). rune run lo pone en RUNE_ROL.
	Rol string
}

// DefaultEnv usa git y ejecuta comandos reales.
func DefaultEnv() Env {
	return Env{
		NoPush: os.Getenv("RUNE_NO_PUSH") == "1",
		Rol:    os.Getenv("RUNE_ROL"),
		CurrentBranch: func(dir string) string {
			// symbolic-ref funciona también en un repo sin commits.
			out, err := exec.Command("git", "-C", dir, "symbolic-ref", "--short", "HEAD").Output()
			if err != nil {
				return ""
			}
			return strings.TrimSpace(string(out))
		},
		Run: func(dir string, argv []string) error {
			cmd := exec.Command(argv[0], argv[1:]...)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
			}
			return nil
		},
		Shell: func(dir, command string) (string, error) {
			// Los comandos de project.yaml los escribe el proyecto, como los
			// de un CI, y pueden encadenar con &&: van por la shell.
			cmd := exec.Command("sh", "-c", command)
			if runtime.GOOS == "windows" {
				cmd = exec.Command("cmd", "/C", command)
			}
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			return string(out), err
		},
	}
}

// Run ejecuta el hook name con el JSON de stdin de Claude Code y devuelve el
// código de salida: 0 sigue, 2 bloquea, otro es un error que no bloquea.
func Run(name string, stdin io.Reader, stderr io.Writer, env Env) int {
	return RunFormat(name, FormatClaude, stdin, io.Discard, stderr, env)
}

// RunFormat es Run para el JSON de otro agente. Gemini CLI y Codex también
// bloquean con el código 2 y el motivo en stderr. Antigravity lee la
// decisión en stdout y deja pasar la herramienta si el hook falla, así que
// con él se responde siempre con 0 y un JSON, y un error también bloquea.
func RunFormat(name, format string, stdin io.Reader, stdout, stderr io.Writer, env Env) int {
	d, err := evaluate(name, format, stdin, stderr, env)
	if format == FormatAntigravity {
		return answerAntigravity(name, d, err, stdout, stderr)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if d.Block {
		_, _ = fmt.Fprintln(stderr, d.Reason)
		return 2
	}
	return 0
}

// evaluate lee el evento y corre el hook. Un error es una entrada que no se
// pudo leer o un hook que no existe.
func evaluate(name, format string, stdin io.Reader, stderr io.Writer, env Env) (Decision, error) {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return Decision{}, fmt.Errorf("rune hook %s: %v", name, err)
	}
	ev, err := parseEvent(format, data)
	if err != nil {
		return Decision{}, fmt.Errorf("rune hook %s: entrada inválida: %v", name, err)
	}
	in := ev.in
	if in.AgentType == "" {
		in.AgentType = env.Rol
	}

	var d Decision
	var root string
	switch name {
	case "guard-bash":
		var p *spec.Project
		root, p = findProject(in.Cwd)
		branch := ""
		if root != "" || in.Cwd != "" {
			branch = env.CurrentBranch(firstNonEmpty(root, in.Cwd))
		}
		d = GuardBashAs(in.ToolInput.Command, protected(p), branch, env.NoPush, in.AgentType)
	case "guard-edit":
		// Un parche puede tocar varios archivos: basta uno bloqueado.
		for _, e := range ev.edits {
			var p *spec.Project
			root, p = findProject(filepath.Dir(e.Path))
			if d = GuardEdit(e.Path, e.Text, root, p, in.AgentType); d.Block {
				break
			}
		}
	case "format":
		for _, e := range ev.edits {
			r, p := findProject(filepath.Dir(e.Path))
			if err := Format(e.Path, r, p, env.Run); err != nil {
				// El formato es una comodidad: el lint y las pruebas son los
				// controles. Un fallo queda en stderr, que el agente no ve.
				_, _ = fmt.Fprintf(stderr, "rune hook format: %v\n", err)
			}
		}
		return allow(), nil
	case "gate":
		var p *spec.Project
		root, p = findProject(in.Cwd)
		d = Gate(root, p, in.StopHookActive, env.Shell)
	default:
		return Decision{}, fmt.Errorf("hook desconocido: %s (conocidos: %s)", name, strings.Join(spec.HookNames, ", "))
	}
	if d.Block && root != "" {
		record(root, name, d.Reason, env)
	}
	return d, nil
}

// answerAntigravity responde en el contrato de Antigravity: PreToolUse con
// decision allow o deny, y Stop con decision continue para que el agente
// siga trabajando. Un guardia que no pudo leer el evento bloquea: es la
// única forma de que un error no deje pasar la herramienta.
func answerAntigravity(name string, d Decision, err error, stdout, stderr io.Writer) int {
	out := map[string]string{}
	switch name {
	case "gate":
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
		} else if d.Block {
			out = map[string]string{"decision": "continue", "reason": d.Reason}
		}
	case "format":
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
		}
	default:
		switch {
		case err != nil:
			_, _ = fmt.Fprintln(stderr, err)
			out = map[string]string{"decision": "deny", "reason": "Bloqueado por Runeforge: " + err.Error()}
		case d.Block:
			out = map[string]string{"decision": "deny", "reason": d.Reason}
		default:
			out = map[string]string{"decision": "allow"}
		}
	}
	data, _ := json.Marshal(out)
	_, _ = fmt.Fprintln(stdout, string(data))
	return 0
}

// record deja el bloqueo en el registro de la historia. Es de mejor
// esfuerzo: un error al escribir nunca cambia la decisión del hook.
func record(root, hook, reason string, env Env) {
	historia := ""
	if env.CurrentBranch != nil {
		historia, _ = spec.StoryIDFromBranch(env.CurrentBranch(root))
	}
	tipo := runlog.TipoBloqueo
	if hook == "gate" {
		tipo = runlog.TipoGate
	}
	motivo, _, _ := strings.Cut(reason, "\n")
	_ = runlog.Append(filepath.Join(root, ".rune"), runlog.Event{Historia: historia, Tipo: tipo, Hook: hook, Motivo: motivo})
}

// findProject sube desde dir hasta encontrar .rune/project.yaml. Devuelve la
// raíz y el proyecto, o "" y nil si no hay uno válido.
func findProject(dir string) (string, *spec.Project) {
	if dir == "" {
		return "", nil
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", nil
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, ".rune", "project.yaml"))
		if err == nil {
			p, errs := spec.ParseProject(data)
			if len(errs) > 0 {
				return dir, nil
			}
			return dir, &p
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// protected devuelve las ramas protegidas; sin proyecto, main y master.
func protected(p *spec.Project) []string {
	if p == nil || len(p.RamasProtegidas) == 0 {
		return []string{"main", "master"}
	}
	return p.RamasProtegidas
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

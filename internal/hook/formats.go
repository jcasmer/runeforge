package hook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Formatos del JSON que cada agente le pasa a un hook. Las reglas son las
// mismas para todos: cada formato se traduce a Input y a los archivos que la
// herramienta va a escribir.
const (
	FormatClaude      = "claude"
	FormatGemini      = "gemini"
	FormatCodex       = "codex"
	FormatAntigravity = "antigravity"
)

// Formats son los formatos que entiende rune hook.
var Formats = []string{FormatClaude, FormatGemini, FormatCodex, FormatAntigravity}

// FileEdit es un archivo que la herramienta va a escribir y el texto nuevo.
type FileEdit struct {
	Path string
	Text string
}

// event es lo que los guardias necesitan, sin importar el agente.
type event struct {
	in    Input
	edits []FileEdit
}

// parseEvent traduce el JSON de un agente. Los campos que un formato no trae
// quedan vacíos.
func parseEvent(format string, data []byte) (event, error) {
	switch format {
	case "", FormatClaude:
		var in Input
		if err := json.Unmarshal(data, &in); err != nil {
			return event{}, err
		}
		// Como antes de los otros formatos: guard-edit revisa la edición
		// aunque no traiga ruta, así un secreto en el texto no pasa.
		return event{in: in, edits: []FileEdit{{Path: in.ToolInput.Path(), Text: in.ToolInput.Text()}}}, nil
	case FormatGemini:
		return parseGemini(data)
	case FormatCodex:
		return parseCodex(data)
	case FormatAntigravity:
		return parseAntigravity(data)
	}
	return event{}, fmt.Errorf("formato desconocido %q (conocidos: %s)", format, strings.Join(Formats, ", "))
}

// raw son los campos comunes de Gemini CLI y Codex.
type raw struct {
	HookEventName string         `json:"hook_event_name"`
	ToolName      string         `json:"tool_name"`
	ToolInput     map[string]any `json:"tool_input"`
	Cwd           string         `json:"cwd"`
	AgentType     string         `json:"agent_type"`
}

func (r raw) str(keys ...string) string {
	for _, k := range keys {
		if v, ok := r.ToolInput[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func (r raw) input() Input {
	return Input{HookEventName: r.HookEventName, ToolName: r.ToolName, Cwd: r.Cwd, AgentType: r.AgentType}
}

// parseGemini entiende las herramientas de Gemini CLI: run_shell_command,
// write_file y replace.
func parseGemini(data []byte) (event, error) {
	var r raw
	if err := json.Unmarshal(data, &r); err != nil {
		return event{}, err
	}
	ev := event{in: r.input()}
	switch r.ToolName {
	case "run_shell_command":
		ev.in.ToolInput.Command = r.str("command")
	case "write_file", "replace":
		if p := r.str("file_path", "absolute_path", "path"); p != "" {
			ev.edits = []FileEdit{{Path: abs(r.Cwd, p), Text: r.str("content", "new_string")}}
		}
	}
	return ev, nil
}

// parseCodex entiende las herramientas de Codex: Bash y apply_patch, que
// trae el parche completo en tool_input.command.
func parseCodex(data []byte) (event, error) {
	var r raw
	if err := json.Unmarshal(data, &r); err != nil {
		return event{}, err
	}
	ev := event{in: r.input()}
	switch r.ToolName {
	case "Bash":
		ev.in.ToolInput.Command = r.str("command")
	case "apply_patch", "Edit", "Write":
		for _, e := range patchEdits(r.str("command", "input", "patch")) {
			e.Path = abs(r.Cwd, e.Path)
			ev.edits = append(ev.edits, e)
		}
	}
	return ev, nil
}

// agyEvent es el JSON que Antigravity le pasa a un hook: la herramienta va
// en toolCall, con sus argumentos en args.
type agyEvent struct {
	HookEventName string `json:"hookEventName"`
	Cwd           string `json:"cwd"`
	ToolCall      struct {
		Name string         `json:"name"`
		Args map[string]any `json:"args"`
	} `json:"toolCall"`
	ContinuationActive bool `json:"continuationActive"`
}

// agyEdits son las herramientas de Antigravity que escriben archivos,
// también los nombres retirados que un matcher no reescribe.
var agyEdits = map[string]bool{"write_file": true, "edit_file": true, "write_to_file": true, "replace_file_content": true, "multi_replace_file_content": true}

// agyReads son las herramientas que solo leen.
var agyReads = map[string]bool{"read_file": true, "view_file": true, "list_dir": true, "list_directory": true, "grep_search": true, "find_by_name": true, "codebase_search": true, "view_file_outline": true, "view_code_item": true, "read_url_content": true, "search_web": true, "command_status": true, "read_terminal": true}

// agyShellWords reconocen una herramienta de terminal que no es
// run_command (send_command_input, por ejemplo): su texto se revisa como un
// comando.
var agyShellWords = []string{"command", "shell", "terminal"}

func isAgyShell(name string) bool {
	if name == "run_command" {
		return true
	}
	if agyReads[name] {
		return false
	}
	lower := strings.ToLower(name)
	for _, w := range agyShellWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// agyWriteWords reconocen una herramienta de escritura que no está en la
// lista: es más seguro revisarla como edición que dejarla pasar.
var agyWriteWords = []string{"write", "edit", "replace", "create", "delete", "move", "rename", "patch", "append"}

func isAgyEdit(name string) bool {
	if agyEdits[name] {
		return true
	}
	if agyReads[name] {
		return false
	}
	lower := strings.ToLower(name)
	for _, w := range agyWriteWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// parseAntigravity entiende las herramientas de Antigravity: run_command
// (CommandLine), write_file y edit_file (Path), y cualquier otra que escriba.
// El texto de una edición son todos sus argumentos de texto, para que la
// búsqueda de secretos no dependa del nombre de un campo.
func parseAntigravity(data []byte) (event, error) {
	var a agyEvent
	if err := json.Unmarshal(data, &a); err != nil {
		return event{}, err
	}
	ev := event{in: Input{HookEventName: a.HookEventName, ToolName: a.ToolCall.Name, Cwd: a.Cwd, StopHookActive: a.ContinuationActive}}
	args := a.ToolCall.Args
	if isAgyShell(a.ToolCall.Name) {
		for _, k := range []string{"CommandLine", "Input", "Command", "command", "input"} {
			if v, ok := args[k].(string); ok && v != "" {
				ev.in.ToolInput.Command = v
				break
			}
		}
		return ev, nil
	}
	if !isAgyEdit(a.ToolCall.Name) {
		return ev, nil
	}
	path := ""
	for _, k := range []string{"Path", "TargetFile", "AbsolutePath", "path", "file_path"} {
		if v, ok := args[k].(string); ok && v != "" {
			path = v
			break
		}
	}
	// Una herramienta de escritura sin ruta reconocible no se deja pasar:
	// guard-edit la revisa con una ruta que no es de nadie y el alcance del
	// rol la bloquea si el rol no escribe.
	if path == "" {
		path = "<sin ruta>"
	}
	ev.edits = []FileEdit{{Path: abs(a.Cwd, path), Text: strings.Join(texts(args), "\n")}}
	return ev, nil
}

// texts junta los valores de texto de los argumentos, también los que van
// dentro de listas u objetos (los cambios de multi_replace_file_content).
func texts(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, e := range t {
			out = append(out, texts(e)...)
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []string
		for _, k := range keys {
			out = append(out, texts(t[k])...)
		}
		return out
	}
	return nil
}

// patchEdits lee los archivos de un parche de apply_patch (*** Add File,
// *** Update File, *** Delete File, *** Move to) y las líneas que agrega a
// cada uno.
func patchEdits(patch string) []FileEdit {
	var out []FileEdit
	cur := -1
	for _, line := range strings.Split(patch, "\n") {
		line = strings.TrimRight(line, "\r")
		if name, ok := patchHeader(line); ok {
			out = append(out, FileEdit{Path: name})
			cur = len(out) - 1
			continue
		}
		if cur >= 0 && strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			if out[cur].Text != "" {
				out[cur].Text += "\n"
			}
			out[cur].Text += line[1:]
		}
	}
	return out
}

func patchHeader(line string) (string, bool) {
	for _, p := range []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "} {
		if strings.HasPrefix(line, p) {
			return strings.TrimSpace(strings.TrimPrefix(line, p)), true
		}
	}
	return "", false
}

// abs resuelve una ruta contra el cwd del evento o, si no viene, contra el
// directorio del hook, que el agente lanza en el proyecto.
func abs(cwd, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	if cwd == "" {
		wd, err := os.Getwd()
		if err != nil {
			return p
		}
		cwd = wd
	}
	return filepath.Join(cwd, p)
}

package hook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Formatos del JSON que cada agente le pasa a un hook. Las reglas son las
// mismas para todos: cada formato se traduce a Input y a los archivos que la
// herramienta va a escribir.
const (
	FormatClaude = "claude"
	FormatGemini = "gemini"
	FormatCodex  = "codex"
)

// Formats son los formatos que entiende rune hook.
var Formats = []string{FormatClaude, FormatGemini, FormatCodex}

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
		ev := event{in: in}
		if p := in.ToolInput.Path(); p != "" {
			ev.edits = []FileEdit{{Path: p, Text: in.ToolInput.Text()}}
		}
		return ev, nil
	case FormatGemini:
		return parseGemini(data)
	case FormatCodex:
		return parseCodex(data)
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

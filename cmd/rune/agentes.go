package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

// agenteCmd imprime qué agente corre una etapa según project.yaml.
func agenteCmd(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune agente <etapa> [-dir .rune]\n"
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	etapa := args[0]
	fs := flag.NewFlagSet("agente", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta con project.yaml")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if !spec.ValidEtapa(etapa) {
		_, _ = fmt.Fprintf(stderr, "etapa desconocida %q (válidas: %s)\n", etapa, strings.Join(spec.Etapas, ", "))
		return 2
	}
	p, err := loadProject(*dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, p.AgentFor(etapa))
	return 0
}

func loadProject(dir string) (spec.Project, error) {
	data, err := os.ReadFile(filepath.Join(dir, "project.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		// Sin project.yaml todavía (en la planeación): todo con el agente
		// por defecto.
		return spec.Project{}, nil
	}
	if err != nil {
		return spec.Project{}, err
	}
	p, errs := spec.ParseProject(data)
	if len(errs) > 0 {
		return spec.Project{}, fmt.Errorf("project.yaml: %w", errors.Join(errs...))
	}
	return p, nil
}

// agentLauncher ejecuta un agente y devuelve su código de salida.
type agentLauncher func(dir string, argv, env []string, stdout, stderr io.Writer) (int, error)

func execAgent(dir string, argv, env []string, stdout, stderr io.Writer) (int, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = stdout, stderr, nil
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}

// agentCommand arma la línea de comando para correr un agente sin
// interacción con el prompt dado. Cada uno trae sus hooks (los de Runeforge)
// desde su propia configuración: por eso puede editar sin pedir permiso.
func agentCommand(agente, etapa, prompt string) ([]string, error) {
	// Lo que puede escribir el rol, igual a su lista tools. Lanzado con -p, el
	// rol es la sesión principal y su encabezado no aplica: se pasa aquí.
	// Los guardias lo aplican de nuevo con RUNE_ROL, con cualquier agente.
	scope := spec.RoleEdit(etapa)
	switch agente {
	case "claude":
		argv := []string{"claude", "-p", prompt, "--permission-mode", "acceptEdits"}
		switch scope {
		case spec.EditNone:
			argv = append(argv, "--disallowedTools", "Edit,Write,NotebookEdit")
		case spec.EditDocs:
			argv = append(argv, "--disallowedTools", "Edit,NotebookEdit,Bash")
		}
		return argv, nil
	case "gemini":
		return []string{"gemini", "-p", prompt, "--approval-mode", "auto_edit"}, nil
	case "codex":
		if scope == spec.EditNone {
			return []string{"codex", "exec", "--sandbox", "read-only", prompt}, nil
		}
		return []string{"codex", "exec", "--full-auto", prompt}, nil
	case "antigravity":
		// --no-server usa un servidor propio de esta corrida: los hooks
		// nacen de este proceso y heredan RUNE_ROL. Con el servidor
		// compartido podrían correr sin el rol.
		mode := "accept-edits"
		if scope == spec.EditNone {
			mode = "plan"
		}
		return []string{"agy", "-p", prompt, "--mode", mode, "--no-server"}, nil
	}
	return nil, fmt.Errorf("todavía no hay adaptador para %s", agente)
}

// antigravityHooks es el .agents/hooks.json que escribe rune init -agente
// antigravity. Con Antigravity un hook que no termina a tiempo deja pasar la
// herramienta: gate corre las pruebas, el lint y la cobertura, y tiene más
// tiempo que los guardias.
const antigravityHooks = `{
  "runeforge": {
    "enabled": true,
    "PreToolUse": [
      {
        "matcher": "*",
        "hooks": [
          { "type": "command", "command": "rune hook guard-bash -formato antigravity", "timeout": 30 },
          { "type": "command", "command": "rune hook guard-edit -formato antigravity", "timeout": 30 }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "*",
        "hooks": [
          { "type": "command", "command": "rune hook format -formato antigravity", "timeout": 120 }
        ]
      }
    ],
    "Stop": [
      { "type": "command", "command": "rune hook gate -formato antigravity", "timeout": 1800 }
    ]
  }
}
`

// agentHookFiles son los archivos de hooks que rune init sabe escribir, por
// agente.
var agentHookFiles = map[string]string{"antigravity": antigravityHooks}

// initAgent escribe los hooks de Runeforge para el agente. Si el archivo ya
// existe no lo toca, y avisa si le faltan barreras.
func initAgent(root, agente string, stdout io.Writer) error {
	if agente == "claude" {
		_, _ = fmt.Fprintln(stdout, "claude: los hooks vienen con el plugin de Runeforge (claude plugin install rune@runeforge).")
		return nil
	}
	content, ok := agentHookFiles[agente]
	if !ok {
		if !spec.ValidAgente(agente) {
			return fmt.Errorf("agente desconocido %q (conocidos: %s)", agente, strings.Join(spec.Agentes, ", "))
		}
		return fmt.Errorf("rune init todavía no escribe los hooks de %s; configúralos a mano (ver el README)", agente)
	}
	file := filepath.Join(root, filepath.FromSlash(hookSetups[agente].file))
	if err := writeIfMissing(file, []byte(content), stdout); err != nil {
		return err
	}
	if err := hooksInstalled(root, agente); err != nil {
		_, _ = fmt.Fprintf(stdout, "Aviso: %v. Agrega el grupo runeforge de rune init a ese archivo.\n", err)
	}
	return nil
}

// barrier es un hook de Runeforge que tiene que estar en un evento y cubrir
// ciertas herramientas del agente (las que escriben o corren comandos).
type barrier struct {
	event, hook string
	tools       []string
}

// hookSetup es dónde declara sus hooks cada agente y qué barreras exige
// rune run. Antigravity agrupa los hooks por nombre en el primer nivel.
type hookSetup struct {
	file     string
	grouped  bool
	barriers []barrier
}

var hookSetups = map[string]hookSetup{
	"gemini": {file: ".gemini/settings.json", barriers: []barrier{
		{"BeforeTool", "guard-bash", []string{"run_shell_command"}},
		{"BeforeTool", "guard-edit", []string{"write_file", "replace"}},
		{"AfterAgent", "gate", nil},
	}},
	"codex": {file: ".codex/hooks.json", barriers: []barrier{
		{"PreToolUse", "guard-bash", []string{"Bash"}},
		{"PreToolUse", "guard-edit", []string{"apply_patch"}},
		{"Stop", "gate", nil},
	}},
	"antigravity": {file: ".agents/hooks.json", grouped: true, barriers: []barrier{
		{"PreToolUse", "guard-bash", []string{"run_command"}},
		{"PreToolUse", "guard-edit", []string{"write_file", "edit_file"}},
		{"Stop", "gate", nil},
	}},
}

// handler es un hook declarado: su evento, el matcher de su grupo y su
// comando.
type handler struct {
	event, matcher, command string
}

// rawHandler es un hook en el JSON, suelto o dentro de un grupo con matcher.
type rawHandler struct {
	Type     string       `json:"type"`
	Command  string       `json:"command"`
	Enabled  *bool        `json:"enabled"`
	Disabled bool         `json:"disabled"`
	Matcher  string       `json:"matcher"`
	Hooks    []rawHandler `json:"hooks"`
}

func (h rawHandler) off() bool {
	return h.Disabled || (h.Enabled != nil && !*h.Enabled)
}

// handlers aplana un mapa evento → lista. Un elemento con hooks es un grupo
// con matcher; uno con command es un hook suelto (Stop en Antigravity).
func handlers(events map[string]json.RawMessage) []handler {
	var out []handler
	for ev, raw := range events {
		var list []rawHandler
		if json.Unmarshal(raw, &list) != nil {
			continue
		}
		for _, item := range list {
			if item.off() {
				continue
			}
			inner := item.Hooks
			matcher := item.Matcher
			if len(inner) == 0 {
				inner, matcher = []rawHandler{item}, ""
			}
			for _, h := range inner {
				if h.off() || (h.Type != "" && h.Type != "command") {
					continue
				}
				out = append(out, handler{event: ev, matcher: matcher, command: h.Command})
			}
		}
	}
	return out
}

// parseHooks lee el archivo de hooks de un agente.
func parseHooks(data []byte, grouped bool) ([]handler, error) {
	if !grouped {
		var cfg struct {
			Hooks map[string]json.RawMessage `json:"hooks"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, err
		}
		return handlers(cfg.Hooks), nil
	}
	// Antigravity: {"nombre": {"enabled": true, "PreToolUse": [...], ...}}
	var groups map[string]map[string]json.RawMessage
	if err := json.Unmarshal(data, &groups); err != nil {
		return nil, err
	}
	var out []handler
	for _, g := range groups {
		if raw, ok := g["enabled"]; ok && string(raw) == "false" {
			continue
		}
		delete(g, "enabled")
		out = append(out, handlers(g)...)
	}
	return out, nil
}

// covers dice si un matcher alcanza a la herramienta. Sin matcher, o con *,
// alcanza a todas; si no, es una expresión regular sobre el nombre. Se lee
// anclada al nombre completo: si el agente no la ancla, rune run rechaza una
// configuración que sí protegía, pero nunca acepta una que no protege.
func covers(matcher, tool string) bool {
	if matcher == "" || matcher == "*" {
		return true
	}
	re, err := regexp.Compile("^(?:" + matcher + ")$")
	return err == nil && re.MatchString(tool)
}

// hooksInstalled dice si los hooks de Runeforge están configurados para el
// agente en el proyecto. rune run no lanza un agente sin sus barreras: sin
// hooks, un agente que edita sin pedir permiso no tendría ningún control.
// Lee el JSON: cada barrera tiene que ser un hook activo de tipo command en
// su evento, con un matcher que alcance a las herramientas que revisa.
func hooksInstalled(root, agente string) error {
	if agente == "claude" {
		// Los hooks vienen con el plugin de Claude Code.
		return nil
	}
	setup, ok := hookSetups[agente]
	if !ok {
		return fmt.Errorf("todavía no hay adaptador para %s", agente)
	}
	missing := func(what string) error {
		return fmt.Errorf("faltan los hooks de Runeforge para %s en %s (%s): sin ellos el agente correría sin barreras", agente, setup.file, what)
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(setup.file)))
	if err != nil {
		return missing("no se pudo leer")
	}
	hs, err := parseHooks(data, setup.grouped)
	if err != nil {
		return missing("el JSON no es válido")
	}
	for _, b := range setup.barriers {
		tools := b.tools
		if len(tools) == 0 {
			tools = []string{""}
		}
		for _, tool := range tools {
			found := false
			for _, h := range hs {
				if name, ok := runeHook(h.command, agente); ok && name == b.hook && h.event == b.event && covers(h.matcher, tool) {
					found = true
					break
				}
			}
			if !found {
				what := fmt.Sprintf("%s en %s", b.hook, b.event)
				if tool != "" {
					what += " para " + tool
				}
				return missing(what)
			}
		}
	}
	return nil
}

// runeHook reconoce `rune hook <nombre> -formato <agente>`, con rune por
// su nombre o por su ruta.
func runeHook(command, agente string) (string, bool) {
	f := strings.Fields(command)
	if len(f) != 5 || f[1] != "hook" || f[3] != "-formato" || f[4] != agente {
		return "", false
	}
	base := strings.ToLower(path.Base(strings.ReplaceAll(strings.Trim(f[0], `"'`), `\`, "/")))
	if base != "rune" && base != "rune.exe" {
		return "", false
	}
	return f[2], true
}

// agentRun corre una etapa con el agente que le asigna project.yaml: arma el
// prompt con el rol y sus skills, pasa el rol en RUNE_ROL para los hooks y
// deja en el registro qué agente la corrió.
func agentRun(args []string, stdout, stderr io.Writer, launch agentLauncher) int {
	const usage = "Uso: rune run <etapa> -tarea \"…\" | -tarea-archivo <archivo> [-historia id] [-plugin <carpeta>] [-dir .rune]\n"
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	etapa := args[0]
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	historia := fs.String("historia", "", "historia sobre la que trabaja la etapa")
	tarea := fs.String("tarea", "", "lo que tiene que hacer la etapa")
	tareaArchivo := fs.String("tarea-archivo", "", "archivo con lo que tiene que hacer la etapa")
	plugin := fs.String("plugin", os.Getenv("CLAUDE_PLUGIN_ROOT"), "carpeta del plugin de Runeforge (agents/ y skills/)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if !spec.ValidEtapa(etapa) {
		_, _ = fmt.Fprintf(stderr, "etapa desconocida %q (válidas: %s)\n", etapa, strings.Join(spec.Etapas, ", "))
		return 2
	}
	if *historia != "" && !spec.ValidStoryID(*historia) {
		return fail(fmt.Errorf("id de historia inválido %q", *historia))
	}
	task := *tarea
	if *tareaArchivo != "" {
		data, err := os.ReadFile(*tareaArchivo)
		if err != nil {
			return fail(err)
		}
		task = string(data)
	}
	if strings.TrimSpace(task) == "" || *plugin == "" {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}

	p, err := loadProject(*dir)
	if err != nil {
		return fail(err)
	}
	agente := p.AgentFor(etapa)
	root := filepath.Dir(*dir)
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if err := hooksInstalled(root, agente); err != nil {
		return fail(err)
	}
	prompt, err := rolePrompt(*dir, *plugin, etapa, *historia, task)
	if err != nil {
		return fail(err)
	}
	argv, err := agentCommand(agente, etapa, prompt)
	if err != nil {
		return fail(err)
	}
	if err := runlog.Append(*dir, runlog.Event{Historia: *historia, Tipo: runlog.TipoAgente, Etapa: etapa, Agente: agente}); err != nil {
		return fail(err)
	}
	_, _ = fmt.Fprintf(stderr, "rune run: %s con %s\n", etapa, agente)
	env := []string{"RUNE_ROL=" + etapa}
	if *historia != "" {
		env = append(env, "RUNE_HISTORIA="+*historia)
	}
	code, err := launch(root, argv, env, stdout, stderr)
	if err != nil {
		return fail(fmt.Errorf("no se pudo correr %s: %w", spec.AgentCLI[agente], err))
	}
	return code
}

// rolePrompt arma el prompt de una etapa: la definición del rol (el mismo
// archivo de agents/ que usa Claude Code), sus skills según rune skills y la
// tarea. Va entero en el prompt para que sirva igual en cualquier agente.
func rolePrompt(dir, plugin, etapa, historia, task string) (string, error) {
	data, err := os.ReadFile(filepath.Join(plugin, "agents", etapa+".md"))
	if err != nil {
		return "", fmt.Errorf("no encontré el rol %s en %s: %w", etapa, plugin, err)
	}
	role := string(data)
	// Sin el encabezado de Claude Code (name, tools, model): solo las
	// instrucciones.
	if strings.HasPrefix(role, "---") {
		if _, body, ok := strings.Cut(role[3:], "\n---"); ok {
			role = strings.TrimLeft(body, "\n")
		}
	}
	skills, err := spec.ResolveStageSkills(dir, filepath.Join(plugin, "skills"), etapa, historia)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Trabajas como el rol %s de Runeforge. Tus instrucciones:\n\n%s\n", etapa, strings.TrimSpace(role))
	if len(skills) > 0 {
		b.WriteString("\n## Skills\nLéelas completas antes de empezar y síguelas:\n")
		for _, s := range skills {
			fmt.Fprintf(&b, "- %s: %s\n", s.Nombre, s.Ruta)
		}
	}
	if historia != "" {
		fmt.Fprintf(&b, "\n## Historia\n%s (está en .rune/stories.json)\n", historia)
	}
	fmt.Fprintf(&b, "\n## Tarea\n%s\n", strings.TrimSpace(task))
	return b.String(), nil
}

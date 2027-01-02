// Comando rune: la CLI del flujo agéntico de Runeforge.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	iofs "io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/jcasmer/runeforge"
	"github.com/jcasmer/runeforge/internal/desktop"
	"github.com/jcasmer/runeforge/internal/fuentes"
	"github.com/jcasmer/runeforge/internal/hook"
	"github.com/jcasmer/runeforge/internal/human"
	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
	"github.com/jcasmer/runeforge/internal/studio"
)

const usage = `Uso: rune <comando> [opciones]

Comandos:
  version                    muestra la versión
  init [-github] [-agente a] crea .rune/project.yaml (con -github, los workflows; con -agente, los hooks de ese agente) si no existen
  doctor                     comprueba que el proyecto esté listo para el flujo
  validate                   valida épicas, historias y project.yaml de una carpeta .rune
  story mark <id> -pasa=...  registra el resultado de un intento de una historia
  story status <id>          0 pasó, 1 pendiente, 3 tope, 4 replanear, 5 descartada
  story id -issue|-branch    saca el id de la historia de un issue o de una rama
  story add <archivo>        agrega a stories.json las historias nuevas del planificador, validadas
  story decide <id> <decisión> -motivo "…"
                             decide sobre una historia: otro-intento, replanear, descartar, reactivar
  checkpoint <id> <nombre>   guarda el commit actual como punto al que se puede volver
  checkpoint list <id>       lista los checkpoints de una historia
  checkpoint restore <id> <nombre> -motivo "…"
                             vuelve la historia a un checkpoint con un commit nuevo
  skills <etapa> [-historia <id>]
                             lista las skills de una etapa (project.yaml y la épica) y lo registra
  fuentes <subcomando>       recolección: listar, subir, agregar, quitar, preparar y check
  dominio check              revisa dominio.md y qué historias cubren cada regla de negocio
  approve <etapa>            aprueba la versión actual: fuentes, dominio, prd o arquitectura
  approval status <etapa>    0 aprobada, 1 falta, 3 venció porque el documento cambió
  approval plan              0 si el plan de una historia, épica o incremento está aprobado
  cover -min <N> <perfil>    falla si la cobertura de un perfil de Go queda bajo N
  cover -base <b> <perfil>   falla si la cobertura baja respecto al perfil base
  review check <archivo>     lee el veredicto de una revisión: 0 aprobada, 1 con hallazgos
  report [-json]             resume el registro de .rune/runs: intentos, bloqueos, costo
  log corrida -historia <id> -execution <archivo>
                             registra costo, duración y turnos de una corrida del agente
  studio [carpeta]           abre Runeforge Studio en una ventana de aplicación (Edge o Chrome)
  ui [-addr 127.0.0.1:7777]  sirve Runeforge Studio para abrirlo en el navegador
  hook <nombre> [-formato f] ejecuta un hook con el JSON de stdin (claude, gemini o codex)
  agente <etapa>             qué agente corre una etapa según project.yaml
  run <etapa> -tarea "…"     corre una etapa con su agente, su rol y sus skills
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 && launchedByDoubleClick() {
		return explorerLaunch(stdin, stdout, stderr, studioCmd)
	}
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		_, _ = fmt.Fprintln(stdout, runeforge.Version())
		return 0
	case "init":
		return initCmd(args[1:], stdout, stderr)
	case "doctor":
		return doctor(args[1:], stdout, stderr)
	case "validate":
		return validate(args[1:], stdout, stderr)
	case "agente":
		return agenteCmd(args[1:], stdout, stderr)
	case "run":
		return agentRun(args[1:], stdout, stderr, execAgent)
	case "story":
		return story(args[1:], stdout, stderr)
	case "cover":
		return cover(args[1:], stdout, stderr)
	case "review":
		return review(args[1:], stdout, stderr)
	case "checkpoint":
		return checkpointCmd(args[1:], stdout, stderr)
	case "skills":
		return skillsCmd(args[1:], stdout, stderr)
	case "fuentes":
		return fuentesCmd(args[1:], stdout, stderr)
	case "dominio":
		return dominioCmd(args[1:], stdout, stderr)
	case "approve":
		return approveCmd(args[1:], stdout, stderr)
	case "approval":
		return approvalCmd(args[1:], stdout, stderr)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "log":
		return logCmd(args[1:], stdout, stderr)
	case "ui":
		return uiCmd(args[1:], stdout, stderr)
	case "studio":
		return studioCmd(args[1:], stdout, stderr)
	case "hook":
		// rune hook <nombre> [-formato claude|gemini|codex|antigravity]
		switch {
		case len(args) == 2:
			return hook.Run(args[1], stdin, stderr, hook.DefaultEnv())
		case len(args) == 4 && args[2] == "-formato":
			return hook.RunFormat(args[1], args[3], stdin, stdout, stderr, hook.DefaultEnv())
		}
		_, _ = fmt.Fprintf(stderr, "Uso: rune hook <%s> [-formato %s]\n", strings.Join(spec.HookNames, "|"), strings.Join(hook.Formats, "|"))
		return 2
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "comando desconocido: %s\n\n%s", args[0], usage)
		return 2
	}
}

func validate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta con epics/, stories.json y project.yaml")
	skills := fs.String("skills", "skills", "carpeta del catálogo de skills")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	errs := spec.ValidateDir(*dir, *skills)
	// Los avisos no hacen fallar la validación: dicen qué se puede mejorar.
	if data, err := os.ReadFile(filepath.Join(*dir, "project.yaml")); err == nil {
		if p, perrs := spec.ParseProject(data); len(perrs) == 0 {
			for _, w := range p.AgentWarnings() {
				_, _ = fmt.Fprintf(stdout, "Aviso: %s\n", w)
			}
		}
	}
	if len(errs) > 0 {
		_, _ = fmt.Fprintf(stderr, "%d problema(s) en %s:\n", len(errs), *dir)
		for _, err := range errs {
			_, _ = fmt.Fprintf(stderr, "  - %v\n", err)
		}
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s es válido\n", *dir)
	return 0
}

func initCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "raíz del proyecto")
	github := fs.Bool("github", false, "copia también los workflows y la plantilla de issue a .github")
	agente := fs.String("agente", "", "escribe los hooks de Runeforge para ese agente (antigravity)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	path := filepath.Join(*root, ".rune", "project.yaml")
	if err := writeIfMissing(path, runeforge.ProjectTemplate(), stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := fuentes.EnsureIgnored(*root, filepath.Join(*root, ".rune")); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if *agente != "" {
		if err := initAgent(*root, *agente, stdout); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if *github {
		if err := copyGitHubTemplates(filepath.Join(*root, ".github"), stdout); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, "\nFalta en GitHub: la Claude GitHub App, el secreto ANTHROPIC_API_KEY o CLAUDE_CODE_OAUTH_TOKEN y la etiqueta rune:historia.")
	}
	return 0
}

// writeIfMissing crea path con data; si ya existe, no lo toca.
func writeIfMissing(path string, data []byte, stdout io.Writer) error {
	if _, err := os.Stat(path); err == nil {
		_, _ = fmt.Fprintf(stdout, "%s ya existe; no se modifica\n", path)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "creado %s\n", path)
	return nil
}

func copyGitHubTemplates(dest string, stdout io.Writer) error {
	src := runeforge.GitHubTemplates()
	return iofs.WalkDir(src, ".", func(p string, d iofs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := iofs.ReadFile(src, p)
		if err != nil {
			return err
		}
		return writeIfMissing(filepath.Join(dest, filepath.FromSlash(p)), data, stdout)
	})
}

func doctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "raíz del proyecto")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return report(spec.Doctor(*root, nil), stdout)
}

func report(checks []spec.Check, w io.Writer) int {
	for _, c := range checks {
		mark := "ok"
		if !c.OK {
			mark = "FALTA"
		}
		_, _ = fmt.Fprintf(w, "%-6s %-18s %s\n", mark, c.Name, c.Info)
	}
	if !spec.AllOK(checks) {
		_, _ = fmt.Fprintln(w, "\nEl proyecto no está listo: corrige lo marcado como FALTA.")
		return 1
	}
	_, _ = fmt.Fprintln(w, "\nEl proyecto está listo.")
	return 0
}

func story(args []string, stdout, stderr io.Writer) int {
	const usageStory = "Uso: rune story mark <id> -pasa=true|false | rune story status <id> | rune story id -issue <archivo> | -branch <rama> | rune story decide <id> <decisión> -motivo \"…\" | rune story add <archivo>\n"
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usageStory)
		return 2
	}
	switch args[0] {
	case "mark":
		return storyMark(args[1:], stdout, stderr)
	case "status":
		return storyStatus(args[1:], stdout, stderr)
	case "id":
		return storyID(args[1:], stdout, stderr)
	case "decide":
		return storyDecide(args[1:], stdout, stderr)
	case "add":
		return storyAdd(args[1:], stdout, stderr)
	default:
		_, _ = fmt.Fprint(stderr, usageStory)
		return 2
	}
}

func storyMark(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		_, _ = fmt.Fprint(stderr, "Uso: rune story mark <id> -pasa=true|false [-file .rune/stories.json]\n")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("story mark", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pasa := fs.Bool("pasa", false, "si el intento pasó")
	file := fs.String("file", filepath.Join(".rune", "stories.json"), "archivo de historias")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}

	s, err := spec.MarkStory(*file, id, *pasa)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		if errors.Is(err, spec.ErrTopeIntentos) {
			return 3
		}
		return 1
	}
	passed := s.Pasa
	if err := runlog.Append(filepath.Dir(*file), runlog.Event{Historia: s.ID, Tipo: runlog.TipoIntento, Pasa: &passed, Intento: s.Intentos}); err != nil {
		// El intento ya quedó en stories.json; el registro es complementario.
		_, _ = fmt.Fprintf(stderr, "aviso: no se pudo escribir el registro: %v\n", err)
	}
	_, _ = fmt.Fprintf(stdout, "%s: pasa=%t intentos=%d\n", s.ID, s.Pasa, s.Intentos)
	return 0
}

// storyStatus sale con 0 si la historia pasó, 1 si está pendiente, 3 si
// llegó al tope de intentos y 2 si hay un error. Los workflows deciden con
// ese código.
func storyStatus(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		_, _ = fmt.Fprint(stderr, "Uso: rune story status <id> [-file .rune/stories.json]\n")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("story status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("file", filepath.Join(".rune", "stories.json"), "archivo de historias")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	s, state, err := spec.StoryStatus(*file, id)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	switch state {
	case spec.StoryPassed:
		_, _ = fmt.Fprintf(stdout, "%s: pasó en %d intento(s)\n", s.ID, s.Intentos)
		return 0
	case spec.StoryExhausted:
		_, _ = fmt.Fprintf(stdout, "%s: llegó al tope de %d intentos sin pasar\n", s.ID, s.Tope())
		return 3
	case spec.StoryReplan:
		_, _ = fmt.Fprintf(stdout, "%s: devuelta al planificador por una persona\n", s.ID)
		return 4
	case spec.StoryDiscarded:
		_, _ = fmt.Fprintf(stdout, "%s: descartada por una persona\n", s.ID)
		return 5
	default:
		_, _ = fmt.Fprintf(stdout, "%s: pendiente, %d de %d intentos usados\n", s.ID, s.Intentos, s.Tope())
		return 1
	}
}

func storyID(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("story id", flag.ContinueOnError)
	fs.SetOutput(stderr)
	issue := fs.String("issue", "", "archivo con el cuerpo de un issue creado con la plantilla de historia")
	branch := fs.String("branch", "", "nombre de una rama feat/<id>")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var id string
	var err error
	switch {
	case *issue != "" && *branch == "":
		var data []byte
		if data, err = os.ReadFile(*issue); err == nil {
			id, err = spec.StoryIDFromIssue(string(data))
		}
	case *branch != "" && *issue == "":
		id, err = spec.StoryIDFromBranch(*branch)
	default:
		_, _ = fmt.Fprint(stderr, "Uso: rune story id -issue <archivo> | -branch <rama>\n")
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, id)
	return 0
}

func cover(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cover", flag.ContinueOnError)
	fs.SetOutput(stderr)
	minimum := fs.Float64("min", 0, "porcentaje mínimo de sentencias cubiertas")
	base := fs.String("base", "", "perfil de la rama base: falla si la cobertura baja respecto a él")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || *minimum < 0 || *minimum > 100 || (*minimum == 0 && *base == "") {
		_, _ = fmt.Fprint(stderr, "Uso: rune cover [-min <1-100>] [-base <perfil base>] <perfil de go test -coverprofile>\n")
		return 2
	}
	pct, err := readCoverage(fs.Arg(0))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	ok := true
	if *minimum > 0 {
		if pct < *minimum {
			_, _ = fmt.Fprintf(stderr, "cobertura %.1f%%, bajo el mínimo de %.1f%%\n", pct, *minimum)
			ok = false
		} else {
			_, _ = fmt.Fprintf(stdout, "cobertura %.1f%% (mínimo %.1f%%)\n", pct, *minimum)
		}
	}
	if *base != "" {
		basePct, err := readCoverage(*base)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		// Se compara con una décima de tolerancia: el redondeo de un
		// refactor no debe bloquear un PR.
		if pct < basePct-0.1 {
			_, _ = fmt.Fprintf(stderr, "la cobertura bajó: %.1f%% en la base, %.1f%% en el cambio\n", basePct, pct)
			ok = false
		} else {
			_, _ = fmt.Fprintf(stdout, "cobertura %.1f%% (base %.1f%%)\n", pct, basePct)
		}
	}
	if !ok {
		return 1
	}
	return 0
}

func readCoverage(path string) (float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	pct, err := spec.GoCoverage(data)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return pct, nil
}

func review(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "check" {
		_, _ = fmt.Fprint(stderr, "Uso: rune review check <archivo de revisión>\n")
		return 2
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	approved, err := spec.ParseVerdict(data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", args[1], err)
		return 2
	}
	if !approved {
		_, _ = fmt.Fprintln(stdout, spec.VerdictBlocking)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, spec.VerdictApproved)
	return 0
}

func runReport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	asJSON := fs.Bool("json", false, "salida en JSON, para el dashboard")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	events, err := runlog.Load(*dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	rep := runlog.Summarize(events)
	if *asJSON {
		data, err := rep.JSON()
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, string(data))
		return 0
	}
	_, _ = fmt.Fprint(stdout, rep.Markdown())
	return 0
}

func logCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "corrida" {
		_, _ = fmt.Fprint(stderr, "Uso: rune log corrida -historia <id> -execution <archivo> [-dir .rune]\n")
		return 2
	}
	fs := flag.NewFlagSet("log corrida", flag.ContinueOnError)
	fs.SetOutput(stderr)
	historia := fs.String("historia", "", "id de la historia")
	execution := fs.String("execution", "", "archivo de ejecución de claude-code-action")
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if *historia == "" || *execution == "" {
		_, _ = fmt.Fprint(stderr, "Uso: rune log corrida -historia <id> -execution <archivo> [-dir .rune]\n")
		return 2
	}
	data, err := os.ReadFile(*execution)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	e, err := runlog.CorridaFromExecution(*historia, data)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := runlog.Append(*dir, e); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s: corrida de %d turnos, US$ %.2f\n", e.Historia, e.Turnos, e.CostoUSD)
	return 0
}

func uiCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:7777", "dirección local donde escucha el panel")
	root := fs.String("root", ".", "raíz del proyecto")
	fetch := fs.Duration("fetch", 0, "cada cuánto hacer git fetch para ver las corridas de GitHub (0: nunca)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := checkLocal(*addr); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	config, err := os.UserConfigDir()
	if err != nil {
		config = os.TempDir()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return runStudio(ctx, studioOptions{root: *root, addr: *addr, fetch: *fetch, noWindow: true, config: config}, stdout, stderr)
}

// checkLocal rechaza una dirección que no sea de la máquina local: el panel
// muestra el estado del repo y no debe quedar expuesto en la red.
func checkLocal(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		return errors.New("rune ui solo escucha en la máquina local: usa 127.0.0.1:<puerto>")
	}
	return nil
}

// newUIServer arma el servidor de Studio: la pantalla de inicio y, si root
// es un proyecto, ese proyecto abierto. config es la carpeta de
// configuración del usuario, donde se guardan los proyectos recientes.
func newUIServer(addr, root, config string) (*http.Server, *studio.Hub, error) {
	if err := checkLocal(addr); err != nil {
		return nil, nil, err
	}
	token, err := studio.NewToken()
	if err != nil {
		return nil, nil, err
	}
	hub := &studio.Hub{
		Files:   studio.Web(),
		Token:   token,
		Project: newProjectHandler,
		Pick:    folderPicker(),
	}
	if filepath.IsAbs(config) {
		// Sin una carpeta de configuración absoluta no se guardan recientes:
		// una ruta relativa los dejaría en la carpeta donde se corre rune.
		hub.RecentFile = filepath.Join(config, "runeforge", "recientes.json")
	}
	if studio.IsProject(root) {
		if err := hub.Open(root); err != nil {
			return nil, nil, err
		}
	}
	return &http.Server{Addr: addr, Handler: hub.Handler(), ReadHeaderTimeout: 5 * time.Second}, hub, nil
}

// newProjectHandler arma el panel de un proyecto con sus acciones.
func newProjectHandler(root, token string) http.Handler {
	return projectServer(root, token).Handler()
}

// projectServer arma el servidor del panel de un proyecto.
func projectServer(root, token string) studio.Server {
	opts := studio.Options{Root: root, Git: runCmd("git")}
	if _, err := exec.LookPath("gh"); err == nil {
		opts.GH = runCmd("gh")
	}
	return studio.Server{
		Build:   func() (studio.State, error) { return studio.Build(opts) },
		Files:   studio.Web(),
		RuneDir: filepath.Join(root, ".rune"),
		Token:   token,
		Who:     func() string { return human.Who(root) },
		Decide: func(id, decision, motivo, por string) (string, error) {
			return studio.DecideOnStoryBranch(opts, id, decision, motivo, por)
		},
		Restore: func(id, nombre, motivo, por string) (string, error) {
			return studio.RestoreOnStoryBranch(opts, id, nombre, motivo, por)
		},
		Run: func(prompt string) error { return openAgentTerminal(root, prompt, exec.LookPath, execLauncher) },
	}
}

// openAgentTerminal abre una terminal en root con Claude Code corriendo
// prompt. La terminal queda a la vista y Claude Code pide permiso para cada
// comando, como si la persona lo hubiera escrito.
func openAgentTerminal(root, prompt string, lookPath func(string) (string, error), launch launcher) error {
	if _, err := lookPath("claude"); err != nil {
		return errors.New("no encontré claude en el PATH: instala Claude Code (https://code.claude.com) y vuelve a abrir Studio")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	name, args, err := desktop.Terminal(runtime.GOOS, abs, []string{"claude", prompt}, lookPath)
	if err != nil {
		return err
	}
	_, err = launch(name, args)
	return err
}

// runCmd devuelve un studio.Runner que ejecuta name con los argumentos dados.
func runCmd(name string) studio.Runner {
	return func(dir string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		return string(out), err
	}
}

func storyDecide(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune story decide <id> <otro-intento|replanear|descartar|reactivar> -motivo \"…\" [-por nombre] [-file .rune/stories.json]\n"
	if len(args) < 2 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	id, decision := args[0], args[1]
	fs := flag.NewFlagSet("story decide", flag.ContinueOnError)
	fs.SetOutput(stderr)
	motivo := fs.String("motivo", "", "por qué se toma la decisión (obligatorio)")
	por := fs.String("por", "", "quién decide (por defecto, user.name de git)")
	file := fs.String("file", filepath.Join(".rune", "stories.json"), "archivo de historias")
	if err := fs.Parse(args[2:]); err != nil {
		return 2
	}
	runeDir := filepath.Dir(*file)
	root := filepath.Dir(runeDir)
	who := *por
	if who == "" {
		who = human.Who(root)
	}
	// Como en Studio: la decisión queda en la rama de la historia.
	msg, story, err := human.DecideOnBranch(root, human.Git(runCmd("git")), id, decision, *motivo, who)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	estado := "en el flujo"
	if story.Estado != "" {
		estado = story.Estado
	}
	_, _ = fmt.Fprintf(stdout, "%s (%s)\nIntentos: %d de %d. Estado: %s.\n", msg, decision, story.Intentos, story.Tope(), estado)
	return 0
}

// skillsCmd imprime las skills de una etapa, una por línea con su ruta
// (nombre<TAB>ruta), para que el flujo se las pase al subagente. Deja en el
// registro qué skills recibió la etapa.
func skillsCmd(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune skills <etapa> [-historia <id>] [-base <rama>] [-dir .rune] [-skills <catálogo del plugin>]\n"
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	etapa := args[0]
	fs := flag.NewFlagSet("skills", flag.ContinueOnError)
	fs.SetOutput(stderr)
	historia := fs.String("historia", "", "historia (obligatoria en qa, desarrollador y tech-lead)")
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	defSkills := "skills"
	if root := os.Getenv("CLAUDE_PLUGIN_ROOT"); root != "" {
		defSkills = filepath.Join(root, "skills")
	}
	skillsDir := fs.String("skills", defSkills, "catálogo de skills del plugin")
	base := fs.String("base", "", "lee project.yaml, las skills del proyecto y las épicas de esta rama, no de la copia (revisión)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	runeDir := *dir
	if *base != "" {
		// En una revisión, la configuración sale de la rama base: el autor
		// del cambio no puede elegir con qué skills lo revisan.
		d, cleanup, err := runeDirAt(runCmd("git"), *dir, *base)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		defer cleanup()
		runeDir = d
	}
	skills, err := spec.ResolveStageSkills(runeDir, *skillsDir, etapa, *historia)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if *base != "" {
		// El worktree se borra al terminar: las skills del proyecto se
		// copian a una carpeta que sigue existiendo cuando el revisor las lee.
		if skills, err = keepProjectSkills(skills); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
	}
	names := make([]string, 0, len(skills))
	for _, s := range skills {
		names = append(names, s.Nombre)
		_, _ = fmt.Fprintf(stdout, "%s\t%s\n", s.Nombre, s.Ruta)
	}
	if len(skills) == 0 {
		_, _ = fmt.Fprintf(stderr, "La etapa %s no tiene skills asignadas.\n", etapa)
	}
	if *base != "" {
		// Una revisión no escribe en el repositorio que revisa.
		return 0
	}
	e := runlog.Event{Historia: *historia, Tipo: runlog.TipoSkills, Etapa: etapa, Skills: names}
	if err := runlog.Append(*dir, e); err != nil {
		_, _ = fmt.Fprintf(stderr, "aviso: no se pudo registrar: %v\n", err)
	}
	return 0
}

// fuentesCmd agrupa la recolección desde la terminal: lo mismo que Studio.
func fuentesCmd(args []string, stdout, stderr io.Writer) int {
	const usage = `Uso: rune fuentes <subcomando> [argumentos] [-dir .rune]
  listar                       rutas declaradas, bandeja y resultado de preparar
  subir <archivo>...           copia archivos a la bandeja (.rune/entrada, fuera de git)
  agregar <ruta|mcp:conector>  declara una fuente en project.yaml
  quitar <ruta|mcp:conector>   la quita de project.yaml (no borra archivos)
  preparar                     convierte Word y Excel a texto y revisa qué se puede leer
  check                        revisa el corpus de .rune/fuentes: índice, resúmenes y secretos
`
	if len(args) < 1 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	sub := args[0]
	fs := flag.NewFlagSet("fuentes "+sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	// -dir puede ir antes o después de las rutas.
	if err := fs.Parse(flagsFirst(args[1:], "dir")); err != nil {
		return 2
	}
	rest := fs.Args()
	root := filepath.Dir(*dir)
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	switch sub {
	case "check":
		if errs := human.CheckCorpus(*dir); len(errs) > 0 {
			_, _ = fmt.Fprintf(stderr, "%d problema(s) en el corpus:\n", len(errs))
			for _, err := range errs {
				_, _ = fmt.Fprintf(stderr, "  - %v\n", err)
			}
			return 1
		}
		_, _ = fmt.Fprintln(stdout, "El corpus es válido. Una persona lo aprueba con `rune approve fuentes` o en Runeforge Studio.")
		return 0
	case "subir":
		if len(rest) == 0 {
			_, _ = fmt.Fprint(stderr, usage)
			return 2
		}
		code := 0
		for _, p := range rest {
			data, err := os.ReadFile(p)
			if err != nil {
				_, _ = fmt.Fprintln(stderr, err)
				code = 1
				continue
			}
			name, err := fuentes.Upload(root, *dir, filepath.Base(p), data)
			if err != nil {
				_, _ = fmt.Fprintln(stderr, err)
				code = 1
				continue
			}
			_, _ = fmt.Fprintf(stdout, "%s → %s\n", p, filepath.Join(*dir, fuentes.InboxDir, name))
		}
		return code
	case "agregar", "quitar":
		if len(rest) != 1 {
			_, _ = fmt.Fprint(stderr, usage)
			return 2
		}
		var list []string
		var err error
		if sub == "agregar" {
			list, err = fuentes.AddSource(root, *dir, rest[0])
		} else {
			list, err = fuentes.RemoveSource(*dir, rest[0])
		}
		if err != nil {
			return fail(err)
		}
		_, _ = fmt.Fprintf(stdout, "Fuentes en project.yaml: %d\n", len(list))
		for _, s := range list {
			_, _ = fmt.Fprintf(stdout, "  %s\n", s)
		}
		return 0
	case "preparar":
		m, err := fuentes.Prepare(root, *dir)
		if err != nil {
			return fail(err)
		}
		printManifest(stdout, m)
		return 0
	case "listar":
		declared, err := fuentes.Declared(*dir)
		if err != nil {
			return fail(err)
		}
		inbox, err := fuentes.InboxFiles(*dir)
		if err != nil {
			return fail(err)
		}
		_, _ = fmt.Fprintf(stdout, "Rutas en project.yaml: %d\n", len(declared))
		for _, s := range declared {
			_, _ = fmt.Fprintf(stdout, "  %s\n", s)
		}
		_, _ = fmt.Fprintf(stdout, "En la bandeja (%s): %d\n", filepath.Join(*dir, fuentes.InboxDir), len(inbox))
		for _, s := range inbox {
			_, _ = fmt.Fprintf(stdout, "  %s\n", s)
		}
		m, err := fuentes.LoadManifest(*dir)
		if err != nil {
			return fail(err)
		}
		if m == nil {
			_, _ = fmt.Fprintln(stdout, "Todavía no se preparó: corre `rune fuentes preparar`.")
			return 0
		}
		printManifest(stdout, *m)
		return 0
	default:
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
}

// flagsFirst mueve al principio las banderas con valor (en names) para que
// flag las lea aunque vengan después de los argumentos: "agregar docs/ -dir x".
func flagsFirst(args []string, names ...string) []string {
	return reorderFlags(args, names, nil)
}

// reorderFlags es flagsFirst con banderas sin valor (bools), como -sin-ventana.
func reorderFlags(args []string, names, bools []string) []string {
	isBool := func(a string) bool {
		for _, n := range bools {
			if a == "-"+n || a == "--"+n || strings.HasPrefix(a, "-"+n+"=") || strings.HasPrefix(a, "--"+n+"=") {
				return true
			}
		}
		return false
	}
	isFlag := func(a string) (bool, bool) { // es bandera, trae el valor pegado
		if isBool(a) {
			return true, true
		}
		for _, n := range names {
			for _, p := range []string{"-" + n, "--" + n} {
				if a == p {
					return true, false
				}
				if strings.HasPrefix(a, p+"=") {
					return true, true
				}
			}
		}
		return false, false
	}
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		ok, inline := isFlag(a)
		switch {
		case !ok:
			rest = append(rest, a)
		case inline || i+1 >= len(args):
			flags = append(flags, a)
		default:
			flags = append(flags, a, args[i+1])
			i++
		}
	}
	return append(flags, rest...)
}

func printManifest(w io.Writer, m fuentes.Manifest) {
	listos, rechazados := 0, 0
	for _, f := range m.Archivos {
		if f.Estado == fuentes.Rechazada {
			rechazados++
		} else {
			listos++
		}
	}
	_, _ = fmt.Fprintf(w, "Preparado: %d listo(s) para leer, %d rechazado(s)\n", listos, rechazados)
	for _, f := range m.Archivos {
		switch f.Estado {
		case fuentes.Rechazada:
			_, _ = fmt.Fprintf(w, "  ✗ %s: %s\n", f.Origen, f.Motivo)
		case fuentes.Convertida:
			_, _ = fmt.Fprintf(w, "  ✓ %s (convertido a texto)\n", f.Origen)
		default:
			_, _ = fmt.Fprintf(w, "  ✓ %s\n", f.Origen)
		}
	}
	for _, c := range m.Conectores {
		_, _ = fmt.Fprintf(w, "  · %s (lo lee el analista con el conector, si está disponible)\n", c)
	}
	for _, src := range m.SinConfirmar {
		_, _ = fmt.Fprintf(w, "  ! %s está en project.yaml pero nadie la declaró: no se lee hasta que corras `rune fuentes agregar %s`\n", src, src)
	}
}

// keepProjectSkills copia la carpeta de cada skill del proyecto a una carpeta
// temporal que no se borra, y devuelve las rutas nuevas.
func keepProjectSkills(skills []spec.Skill) ([]spec.Skill, error) {
	var dst string
	out := make([]spec.Skill, len(skills))
	for i, s := range skills {
		out[i] = s
		if !s.Proyecto {
			continue
		}
		if dst == "" {
			d, err := os.MkdirTemp("", "rune-skills-")
			if err != nil {
				return nil, err
			}
			dst = d
		}
		to := filepath.Join(dst, s.Nombre)
		if err := os.CopyFS(to, os.DirFS(filepath.Dir(s.Ruta))); err != nil {
			return nil, fmt.Errorf("no se pudo copiar la skill %s: %w", s.Nombre, err)
		}
		out[i].Ruta = filepath.Join(to, "SKILL.md")
	}
	return out, nil
}

// runeDirAt abre ref en un worktree temporal y devuelve dónde queda la
// carpeta .rune equivalente a dir. cleanup borra el worktree.
func runeDirAt(git func(dir string, args ...string) (string, error), dir, ref string) (string, func(), error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, err
	}
	top, err := git(filepath.Dir(abs), "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, fmt.Errorf("-base necesita un repositorio git: %w", err)
	}
	top = strings.TrimSpace(top)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	if real, err := filepath.EvalSymlinks(top); err == nil {
		top = real
	}
	rel, err := filepath.Rel(top, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", nil, fmt.Errorf("%s no está dentro del repositorio", dir)
	}
	tmp, err := os.MkdirTemp("", "rune-base-")
	if err != nil {
		return "", nil, err
	}
	_ = os.Remove(tmp) // git worktree add crea la carpeta
	if _, err := git(top, "worktree", "add", "--quiet", "--detach", tmp, ref); err != nil {
		return "", nil, fmt.Errorf("no se pudo abrir la rama base %s: %w", ref, err)
	}
	cleanup := func() { _, _ = git(top, "worktree", "remove", "--force", tmp) }
	return filepath.Join(tmp, rel), cleanup, nil
}

func checkpointCmd(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune checkpoint <id> <nombre> | rune checkpoint list <id> | rune checkpoint restore <id> <nombre> -motivo \"…\"  [-root .]\n"
	if len(args) < 2 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "raíz del proyecto")
	motivo := fs.String("motivo", "", "por qué se vuelve al checkpoint (restore)")
	por := fs.String("por", "", "quién vuelve (restore; por defecto, user.name de git)")
	git := human.Git(runCmd("git"))

	switch args[0] {
	case "list":
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		cps, err := human.CheckpointsOnBranch(*root, git, args[1])
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		if len(cps) == 0 {
			_, _ = fmt.Fprintf(stdout, "%s no tiene checkpoints todavía\n", args[1])
			return 0
		}
		for _, c := range cps {
			_, _ = fmt.Fprintf(stdout, "%-14s %s  %s\n", c.Nombre, c.Commit[:12], c.Fecha.Local().Format("2006-01-02 15:04"))
		}
		return 0
	case "restore":
		if len(args) < 3 {
			_, _ = fmt.Fprint(stderr, usage)
			return 2
		}
		if err := fs.Parse(args[3:]); err != nil {
			return 2
		}
		who := *por
		if who == "" {
			who = human.Who(*root)
		}
		msg, err := human.Restore(*root, git, args[1], args[2], *motivo, who)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, msg)
		return 0
	default:
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		e, err := human.Checkpoint(*root, git, args[0], args[1])
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "%s: checkpoint %s en %s\n", e.Historia, e.Nombre, e.Commit[:12])
		return 0
	}
}

func approveCmd(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune approve <fuentes|dominio|prd|arquitectura> [-feature nombre] [-nota \"…\"] [-por nombre] [-dir .rune]\n"
	if len(args) < 1 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	etapa := args[0]
	fs := flag.NewFlagSet("approve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	nota := fs.String("nota", "", "comentario de la aprobación")
	por := fs.String("por", "", "quién aprueba (por defecto, user.name de git)")
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	feature := fs.String("feature", "", "incremento de .rune/features/ (prd o arquitectura de ese requerimiento)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	etapa = spec.StageID(etapa, *feature)
	who := *por
	if who == "" {
		who = human.Who(filepath.Dir(*dir))
	}
	a, err := human.Approve(*dir, etapa, who, *nota)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s aprobado por %s (%s, %s)\n", etapa, a.Por, a.Archivo, a.SHA256[:12])
	return 0
}

func approvalCmd(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune approval status <fuentes|dominio|prd|arquitectura> [-feature nombre] [-dir .rune] | rune approval plan [-historia id | -epica id | -feature nombre] [-dir .rune]\n"
	if len(args) >= 1 && args[0] == "plan" {
		return approvalPlan(args[1:], stdout, stderr)
	}
	if len(args) < 2 || args[0] != "status" {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	etapa := args[1]
	fs := flag.NewFlagSet("approval status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	feature := fs.String("feature", "", "incremento de .rune/features/")
	if err := fs.Parse(args[2:]); err != nil {
		return 2
	}
	etapa = spec.StageID(etapa, *feature)
	a, st, err := spec.ApprovalStatus(*dir, etapa)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	switch st {
	case spec.ApprovalApproved:
		_, _ = fmt.Fprintf(stdout, "%s: aprobado por %s el %s\n", etapa, a.Por, a.Fecha.Format("2006-01-02 15:04"))
		return 0
	case spec.ApprovalStale:
		_, _ = fmt.Fprintf(stdout, "%s: la aprobación de %s venció porque %s cambió después; hay que aprobarlo de nuevo\n", etapa, a.Por, a.Archivo)
		return 3
	default:
		_, _ = fmt.Fprintf(stdout, "%s: falta la aprobación\n", etapa)
		return 1
	}
}

// storyAdd agrega a stories.json las historias nuevas de un archivo, después
// de validarlas. No cambia las que ya existen.
func storyAdd(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: rune story add <archivo> [-dir .rune]\n"
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("story add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta con epics/ y stories.json")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	added, err := spec.AddStories(*dir, data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "no se agregaron historias:\n%v\n", err)
		return 1
	}
	ids := make([]string, len(added))
	for i, s := range added {
		ids[i] = s.ID
	}
	_, _ = fmt.Fprintf(stdout, "%d historia(s) agregada(s) a stories.json: %s\n", len(added), strings.Join(ids, ", "))
	return 0
}

// approvalPlan dice si el plan de una historia, una épica o un incremento
// está aprobado: 0 listo, 1 falta algo (dice qué). Lo usan /rune:historia y
// /rune:epica antes de empezar.
func approvalPlan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("approval plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta .rune del proyecto")
	historia := fs.String("historia", "", "id de la historia")
	epica := fs.String("epica", "", "id de la épica")
	feature := fs.String("feature", "", "incremento de .rune/features/")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	set := 0
	for _, v := range []string{*historia, *epica, *feature} {
		if v != "" {
			set++
		}
	}
	if set > 1 {
		_, _ = fmt.Fprintln(stderr, "indica solo una: -historia, -epica o -feature")
		return 2
	}
	var err error
	what := "la base"
	switch {
	case *historia != "":
		what = *historia
		err = spec.StoryPlanReady(*dir, *historia)
	case *epica != "":
		what = *epica
		var f string
		if f, err = spec.EpicFeature(*dir, *epica); err == nil {
			err = spec.PlanReady(*dir, f)
		}
	default:
		if *feature != "" {
			what = "el incremento " + *feature
		}
		err = spec.PlanReady(*dir, *feature)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "%s: %v\n", what, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s: el plan está aprobado\n", what)
	return 0
}

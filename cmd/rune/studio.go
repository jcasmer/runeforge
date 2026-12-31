package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	iofs "io/fs"

	"github.com/jcasmer/runeforge/internal/desktop"
	"github.com/jcasmer/runeforge/internal/studio"
)

// launcher arranca un programa y devuelve con qué esperar a que termine.
type launcher func(name string, args []string) (wait func() error, err error)

func execLauncher(name string, args []string) (func() error, error) {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Wait, nil
}

// quickExit es cuánto tarda como mínimo una ventana que de verdad se abrió.
// Si el navegador termina antes, le pasó la URL a una ventana que ya estaba
// abierta con el mismo perfil, y el panel sigue hasta Ctrl+C.
var quickExit = 3 * time.Second

type studioOptions struct {
	root     string
	addr     string // vacío: un puerto libre de 127.0.0.1
	fetch    time.Duration
	browser  string // ruta de un navegador elegido a mano
	noWindow bool
	goos     string
	config   string // carpeta de configuración del usuario, para el perfil
	find     func() (desktop.Browser, bool)
	launch   launcher
}

// studioCmd abre Runeforge Studio como aplicación de escritorio: el panel en
// una ventana propia de Edge o Chrome. Al cerrar la ventana, el panel se
// detiene.
func studioCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("studio", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "raíz del proyecto")
	addr := fs.String("addr", "", "dirección local (por defecto, un puerto libre de 127.0.0.1)")
	fetch := fs.Duration("fetch", 0, "cada cuánto hacer git fetch para ver las corridas de GitHub (0: nunca)")
	browser := fs.String("navegador", "", "ruta de Edge, Chrome u otro navegador basado en Chromium")
	noWindow := fs.Bool("sin-ventana", false, "no abrir ventana: solo el servidor, como rune ui")
	shortcut := fs.Bool("acceso-directo", false, "crea el acceso directo de Runeforge Studio (escritorio y menú Inicio en Windows; menú de aplicaciones en Linux)")
	if err := fs.Parse(reorderFlags(args, []string{"root", "addr", "fetch", "navegador"}, []string{"sin-ventana", "acceso-directo"})); err != nil {
		return 2
	}
	if *shortcut {
		exe, err := os.Executable()
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		config, _ := os.UserConfigDir()
		home, _ := os.UserHomeDir()
		return createShortcut(runtime.GOOS, exe, config, home, os.Getenv, execLauncherEnv, stdout, stderr)
	}
	if fs.NArg() > 1 {
		_, _ = fmt.Fprintln(stderr, "Uso: rune studio [carpeta del proyecto] [-fetch 60s] [-navegador ruta] [-sin-ventana]")
		return 2
	}
	if fs.NArg() == 1 && *root == "." {
		*root = fs.Arg(0) // rune studio E:\proyecto
	}
	config, err := os.UserConfigDir()
	if err != nil {
		config = os.TempDir()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return runStudio(ctx, studioOptions{
		root: *root, addr: *addr, fetch: *fetch, browser: *browser, noWindow: *noWindow,
		goos: runtime.GOOS, config: config,
		find: func() (desktop.Browser, bool) {
			return desktop.Find(runtime.GOOS, os.Getenv, desktop.FileExists, exec.LookPath)
		},
		launch: execLauncher,
	}, stdout, stderr)
}

func runStudio(ctx context.Context, o studioOptions, stdout, stderr io.Writer) int {
	if _, err := os.Stat(o.root); err != nil {
		_, _ = fmt.Fprintf(stderr, "no existe la carpeta del proyecto %s\n", o.root)
		return 2
	}
	addr := o.addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	srv, hub, err := newUIServer(addr, o.root, o.config)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	url := "http://" + ln.Addr().String() + "/"
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	defer shutdown(srv)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if o.fetch > 0 {
		go fetchLoop(ctx, hub.Root, o.fetch)
	}

	if o.noWindow {
		_, _ = fmt.Fprintf(stdout, "Runeforge Studio en %s  (Ctrl+C para salir)\n", url)
		return waitServe(ctx, served, stderr)
	}

	b, ok := desktop.Browser{Name: "tu navegador", Path: o.browser}, o.browser != ""
	if !ok {
		b, ok = o.find()
	}
	if !ok {
		// Sin un navegador con modo app, se abre el navegador por defecto.
		name, args := desktop.OpenDefault(o.goos, url)
		if _, err := o.launch(name, args); err != nil {
			_, _ = fmt.Fprintf(stderr, "no se pudo abrir el navegador: %v\n", err)
		}
		_, _ = fmt.Fprintf(stdout, "No encontré Edge ni Chrome: abrí Runeforge Studio en tu navegador, en %s  (Ctrl+C para salir)\n", url)
		return waitServe(ctx, served, stderr)
	}

	wait, err := o.launch(b.Path, desktop.AppArgs(url, desktop.ProfileDir(o.config, o.root)))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "no se pudo abrir %s: %v\n", b.Path, err)
		_, _ = fmt.Fprintf(stdout, "Runeforge Studio sigue en %s  (Ctrl+C para salir)\n", url)
		return waitServe(ctx, served, stderr)
	}
	_, _ = fmt.Fprintln(stdout, b.Describe(url)+" Ciérrala para salir.")
	started := time.Now()
	closed := make(chan struct{})
	go func() {
		_ = wait()
		close(closed)
	}()
	select {
	case <-ctx.Done():
		return 0
	case err := <-served:
		return serveResult(err, stderr)
	case <-closed:
		if time.Since(started) < quickExit {
			_, _ = fmt.Fprintf(stdout, "La ventana se abrió en una instancia que ya estaba abierta. Runeforge Studio sigue en %s  (Ctrl+C para salir)\n", url)
			return waitServe(ctx, served, stderr)
		}
		return 0
	}
}

func waitServe(ctx context.Context, served <-chan error, stderr io.Writer) int {
	select {
	case <-ctx.Done():
		return 0
	case err := <-served:
		return serveResult(err, stderr)
	}
}

func serveResult(err error, stderr io.Writer) int {
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return 0
	}
	_, _ = fmt.Fprintln(stderr, err)
	return 1
}

// shutdown detiene el panel dejando terminar las peticiones en curso. Los
// eventos (/api/events) quedan abiertos, así que el plazo es corto.
func shutdown(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
}

// fetchLoop trae las ramas de origin cada every, hasta que ctx termine. En
// cada vuelta usa el proyecto abierto en ese momento, que cambia desde la
// pantalla de inicio; sin proyecto abierto no hace nada.
func fetchLoop(ctx context.Context, root func() string, every time.Duration) {
	fetchLoopWith(ctx, root, every, runCmd("git"))
}

func fetchLoopWith(ctx context.Context, root func() string, every time.Duration, git studio.Runner) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if dir := root(); dir != "" {
			_, _ = git(dir, "fetch", "--quiet", "--prune", "origin")
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// launcherEnv arranca un programa con variables extra y espera a que termine.
type launcherEnv func(name string, args, env []string) error

func execLauncherEnv(name string, args, env []string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// createShortcut crea el acceso directo de Runeforge Studio: abre la pantalla
// de inicio, con los proyectos recientes.
func createShortcut(goos, exe, config, home string, getenv func(string) string, run launcherEnv, stdout, stderr io.Writer) int {
	png, err := iofs.ReadFile(studio.Web(), "icon-192.png")
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	var sc desktop.Shortcut
	switch goos {
	case "windows":
		appData := getenv("APPDATA")
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		sc = desktop.WindowsShortcut(exe, config, appData, home, png)
	case "linux":
		data := getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		if sc, err = desktop.LinuxShortcut(exe, config, data, png); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
	default:
		_, _ = fmt.Fprintln(stderr, "En este sistema todavía no se crea el acceso directo: abre Studio con `rune studio`.")
		return 1
	}
	if err := sc.WriteFiles(); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if sc.Name != "" {
		if err := run(sc.Name, sc.Args, sc.Env); err != nil {
			_, _ = fmt.Fprintf(stderr, "no se pudo crear el acceso directo: %v\n", err)
			return 1
		}
	}
	_, _ = fmt.Fprintln(stdout, "Acceso directo de Runeforge Studio creado:")
	for _, w := range sc.Where {
		_, _ = fmt.Fprintf(stdout, "  %s\n", w)
	}
	return 0
}

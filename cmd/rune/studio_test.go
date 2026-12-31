package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jcasmer/runeforge/internal/desktop"
)

// syncBuf es un buffer que se puede leer mientras el panel escribe.
type syncBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func studioProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".rune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".rune", "stories.json"), []byte(`{"historias":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

var urlRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+/`)

// waitURL espera a que el panel diga su URL y comprueba que responde.
func waitURL(t *testing.T, out *syncBuf) string {
	t.Helper()
	for i := 0; i < 100; i++ {
		if u := urlRe.FindString(out.String()); u != "" {
			res, err := http.Get(u + "api/state")
			if err != nil {
				t.Fatalf("el panel no responde en %s: %v", u, err)
			}
			_ = res.Body.Close()
			if res.StatusCode != 200 {
				t.Fatalf("estado %d", res.StatusCode)
			}
			return u
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("el panel no dijo su URL: %q", out.String())
	return ""
}

func TestStudioOpensAppWindow(t *testing.T) {
	root := studioProject(t)
	var gotName string
	var gotArgs []string
	closeWindow := make(chan struct{})
	opts := studioOptions{
		root: root, goos: "windows", config: t.TempDir(),
		find: func() (desktop.Browser, bool) { return desktop.Browser{Name: "Edge", Path: `C:\edge\msedge.exe`}, true },
		launch: func(name string, args []string) (func() error, error) {
			gotName, gotArgs = name, args
			return func() error { <-closeWindow; return nil }, nil
		},
	}
	old := quickExit
	quickExit = 0
	defer func() { quickExit = old }()

	var out, errOut syncBuf
	done := make(chan int)
	go func() { done <- runStudio(context.Background(), opts, &out, &errOut) }()
	u := waitURL(t, &out)
	if gotName != `C:\edge\msedge.exe` || !strings.Contains(strings.Join(gotArgs, " "), "--app="+u) || !strings.Contains(strings.Join(gotArgs, " "), "--user-data-dir="+opts.config) {
		t.Fatalf("se abre en modo app con un perfil propio: %s %v", gotName, gotArgs)
	}
	if !strings.Contains(out.String(), "ventana de Edge") {
		t.Fatalf("salida: %q", out.String())
	}
	close(closeWindow)
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("código %d %q", code, errOut.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("al cerrar la ventana, el panel se detiene")
	}
	if _, err := http.Get(u + "api/state"); err == nil {
		t.Fatal("el servidor quedó escuchando")
	}
}

func TestStudioWindowInExistingInstance(t *testing.T) {
	root := studioProject(t)
	opts := studioOptions{
		root: root, goos: "linux", config: t.TempDir(),
		find:   func() (desktop.Browser, bool) { return desktop.Browser{Name: "Chrome", Path: "chrome"}, true },
		launch: func(string, []string) (func() error, error) { return func() error { return nil }, nil },
	}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut syncBuf
	done := make(chan int)
	go func() { done <- runStudio(ctx, opts, &out, &errOut) }()
	waitURL(t, &out)
	for i := 0; i < 100 && !strings.Contains(out.String(), "ya estaba abierta"); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(out.String(), "ya estaba abierta") {
		t.Fatalf("si el navegador termina enseguida, el panel sigue: %q", out.String())
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("Ctrl+C sale con 0: %d", code)
	}
}

func TestStudioWithoutAppBrowser(t *testing.T) {
	root := studioProject(t)
	var opened []string
	opts := studioOptions{
		root: root, goos: "darwin", config: t.TempDir(),
		find: func() (desktop.Browser, bool) { return desktop.Browser{}, false },
		launch: func(name string, args []string) (func() error, error) {
			opened = append([]string{name}, args...)
			return nil, nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut syncBuf
	done := make(chan int)
	go func() { done <- runStudio(ctx, opts, &out, &errOut) }()
	u := waitURL(t, &out)
	if len(opened) != 2 || opened[0] != "open" || opened[1] != u || !strings.Contains(out.String(), "No encontré Edge ni Chrome") {
		t.Fatalf("sin modo app, el navegador por defecto: %v %q", opened, out.String())
	}
	cancel()
	<-done
}

func TestStudioLaunchErrors(t *testing.T) {
	root := studioProject(t)
	fail := func(string, []string) (func() error, error) { return nil, errors.New("no se puede") }
	for name, o := range map[string]studioOptions{
		"navegador elegido que falla":     {root: root, goos: "linux", browser: "/no/existe", launch: fail},
		"navegador por defecto que falla": {root: root, goos: "linux", find: func() (desktop.Browser, bool) { return desktop.Browser{}, false }, launch: fail},
	} {
		t.Run(name, func(t *testing.T) {
			o.config = t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			var out, errOut syncBuf
			done := make(chan int)
			go func() { done <- runStudio(ctx, o, &out, &errOut) }()
			waitURL(t, &out)
			if !strings.Contains(errOut.String(), "no se pudo abrir") {
				t.Fatalf("el error se explica y el panel sigue: %q", errOut.String())
			}
			cancel()
			<-done
		})
	}
}

func TestStudioNoWindowAndArgs(t *testing.T) {
	root := studioProject(t)
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut syncBuf
	done := make(chan int)
	go func() {
		done <- runStudio(ctx, studioOptions{root: root, noWindow: true, fetch: time.Hour}, &out, &errOut)
	}()
	waitURL(t, &out)
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("%d %q", code, errOut.String())
	}

	var o, e strings.Builder
	if code := runStudio(context.Background(), studioOptions{root: filepath.Join(root, "no")}, &o, &e); code != 2 || !strings.Contains(e.String(), "no existe la carpeta") {
		t.Fatalf("carpeta inexistente: %d %q", code, e.String())
	}
	if code := runStudio(context.Background(), studioOptions{root: root, addr: "0.0.0.0:0"}, &o, &e); code != 2 {
		t.Fatalf("solo local: %d", code)
	}
	if code := studioCmd([]string{"a", "b"}, &o, &e); code != 2 {
		t.Fatalf("dos carpetas: %d", code)
	}
	if code := studioCmd([]string{"-x"}, &o, &e); code != 2 {
		t.Fatalf("bandera desconocida: %d", code)
	}
	if code := studioCmd([]string{filepath.Join(root, "no")}, &o, &e); code != 2 {
		t.Fatalf("carpeta como argumento: %d", code)
	}
}

func TestReorderFlags(t *testing.T) {
	got := reorderFlags([]string{"E:\\p", "-fetch", "60s", "-sin-ventana"}, []string{"fetch"}, []string{"sin-ventana"})
	if strings.Join(got, " ") != "-fetch 60s -sin-ventana E:\\p" {
		t.Fatalf("%v", got)
	}
}

func TestServeResult(t *testing.T) {
	var e strings.Builder
	if serveResult(http.ErrServerClosed, &e) != 0 || serveResult(nil, &e) != 0 || serveResult(errors.New("x"), &e) != 1 {
		t.Fatal("serveResult")
	}
}

func TestDoubleClick(t *testing.T) {
	project := studioProject(t)
	other := t.TempDir()
	config := t.TempDir()
	var opened string
	env := func(cwd string, pick func(string) string, code int) doubleClickEnv {
		return doubleClickEnv{
			cwd: cwd, config: config, pick: pick, stdin: strings.NewReader("\n"),
			studio: func(root string) int { opened = root; return code },
		}
	}
	never := func(string) string { t.Fatal("no debía preguntar"); return "" }

	var out, errOut strings.Builder
	if code := doubleClick(env(project, never, 0), &out, &errOut); code != 0 || opened != project {
		t.Fatalf("la carpeta del .exe con .rune se abre directo: %d %q", code, opened)
	}
	if data, _ := os.ReadFile(lastProjectFile(config)); strings.TrimSpace(string(data)) != project {
		t.Fatalf("se recuerda el último proyecto: %q", data)
	}

	var suggested string
	out.Reset()
	if code := doubleClick(env(other, func(start string) string { suggested = start; return project }, 0), &out, &errOut); code != 0 || suggested != project || !strings.Contains(out.String(), "Elige la carpeta") {
		t.Fatalf("sin .rune pregunta, sugiriendo el último: %d %q %q", code, suggested, out.String())
	}

	out.Reset()
	if code := doubleClick(env(other, func(string) string { return "" }, 0), &out, &errOut); code != 1 || !strings.Contains(out.String(), "Presiona Enter") {
		t.Fatalf("si cancela, la consola espera: %d %q", code, out.String())
	}
	errOut.Reset()
	if code := doubleClick(env(other, func(string) string { return other }, 0), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "no tiene la carpeta .rune") {
		t.Fatalf("una carpeta sin .rune: %d %q", code, errOut.String())
	}
	out.Reset()
	if code := doubleClick(env(project, never, 2), &out, &errOut); code != 2 || !strings.Contains(out.String(), "Presiona Enter") {
		t.Fatalf("si Studio falla, la consola espera: %d %q", code, out.String())
	}
	if launchedByDoubleClick() || pickFolder("x") != "" {
		t.Fatal("fuera de Windows no hay doble clic")
	}
}

func TestExplorerLaunch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	var out, errOut strings.Builder
	// La carpeta del binario de pruebas no es un proyecto y fuera de Windows
	// no hay selector: se explica y la consola espera.
	code := explorerLaunch(strings.NewReader("\n"), &out, &errOut, func([]string, io.Writer, io.Writer) int {
		t.Fatal("no debía abrir Studio")
		return 0
	})
	if code != 1 || !strings.Contains(out.String(), "No elegiste ninguna carpeta") {
		t.Fatalf("%d %q", code, out.String())
	}
}

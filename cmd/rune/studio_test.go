package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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
		done <- runStudio(ctx, studioOptions{root: root, noWindow: true, fetch: time.Hour, config: t.TempDir()}, &out, &errOut)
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
	var opened string
	var out strings.Builder
	env := func(code int) doubleClickEnv {
		return doubleClickEnv{cwd: "/carpeta", stdin: strings.NewReader("\n"), studio: func(root string) int { opened = root; return code }}
	}
	if code := doubleClick(env(0), &out); code != 0 || opened != "/carpeta" || strings.Contains(out.String(), "Presiona Enter") {
		t.Fatalf("abre Studio en la carpeta del ejecutable: %d %q %q", code, opened, out.String())
	}
	out.Reset()
	if code := doubleClick(env(2), &out); code != 2 || !strings.Contains(out.String(), "Presiona Enter") {
		t.Fatalf("si Studio falla, la consola espera: %d %q", code, out.String())
	}
	if launchedByDoubleClick() || pickFolder("x") != "" || folderPicker() != nil {
		t.Fatal("fuera de Windows no hay doble clic ni selector")
	}
}

func TestExplorerLaunch(t *testing.T) {
	var out, errOut strings.Builder
	var got []string
	code := explorerLaunch(strings.NewReader("\n"), &out, &errOut, func(args []string, _ io.Writer, _ io.Writer) int {
		got = args
		return 0
	})
	if code != 0 || len(got) != 1 || got[0] == "" {
		t.Fatalf("abre Studio en la carpeta del ejecutable: %d %v", code, got)
	}
}

func TestCreateShortcut(t *testing.T) {
	home, config := t.TempDir(), t.TempDir()
	var ran string
	var env []string
	run := func(name string, args, e []string) error { ran, env = name, e; return nil }
	getenv := func(string) string { return "" }
	var out, errOut strings.Builder
	if code := createShortcut("windows", `C:\tools\rune.exe`, config, home, getenv, run, &out, &errOut); code != 0 || ran != "powershell" || !strings.Contains(strings.Join(env, " "), `RUNE_EXE=C:\tools\rune.exe`) || !strings.Contains(out.String(), "Runeforge Studio.lnk") {
		t.Fatalf("Windows: %d %s %v %q %q", code, ran, env, out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(config, "runeforge", "runeforge.ico")); err != nil {
		t.Fatal("el ícono queda en la configuración")
	}
	fail := func(string, []string, []string) error { return errors.New("sin PowerShell") }
	if code := createShortcut("windows", "rune.exe", config, home, getenv, fail, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "sin PowerShell") {
		t.Fatalf("un error de PowerShell: %d %q", code, errOut.String())
	}
	out.Reset()
	if code := createShortcut("linux", "/usr/bin/rune", config, home, getenv, fail, &out, &errOut); code != 0 || !strings.Contains(out.String(), filepath.Join(home, ".local", "share", "applications", "runeforge-studio.desktop")) {
		t.Fatalf("Linux: %d %q %q", code, out.String(), errOut.String())
	}
	if code := createShortcut("linux", `/a"b`, config, home, getenv, run, &out, &errOut); code != 1 {
		t.Fatal("ruta con comillas")
	}
	errOut.Reset()
	if code := createShortcut("darwin", "/x", config, home, getenv, run, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "todavía no") {
		t.Fatalf("Mac: %d %q", code, errOut.String())
	}
}

func TestOpenAgentTerminal(t *testing.T) {
	var name string
	var args []string
	launch := func(n string, a []string) (func() error, error) { name, args = n, a; return nil, nil }
	found := func(n string) (string, error) { return "/bin/" + n, nil }
	if err := openAgentTerminal(t.TempDir(), "/rune:historia EP-01-H1", found, launch); err != nil || name == "" || !strings.Contains(strings.Join(args, " "), "/rune:historia EP-01-H1") {
		t.Fatalf("%v %s %v", err, name, args)
	}
	missing := func(n string) (string, error) { return "", errors.New("no") }
	if err := openAgentTerminal(t.TempDir(), "/rune:historia EP-01-H1", missing, launch); err == nil || !strings.Contains(err.Error(), "instala Claude Code") {
		t.Fatalf("sin claude: %v", err)
	}
}

func TestExecLauncherEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("usa sh")
	}
	if err := execLauncherEnv("sh", []string{"-c", `test "$RUNE_X" = uno`}, []string{"RUNE_X=uno"}); err != nil {
		t.Fatal(err)
	}
	if err := execLauncherEnv("sh", []string{"-c", "echo mal >&2; exit 3"}, nil); err == nil || !strings.Contains(err.Error(), "mal") {
		t.Fatalf("el error lleva la salida: %v", err)
	}
}

func TestNewProjectHandler(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".rune"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := newProjectHandler(root, "token")
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/state", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ejecutar":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestProjectServerActions(t *testing.T) {
	root := t.TempDir()
	s := projectServer(root, "token")
	if s.Who() == "" {
		t.Error("siempre hay alguien")
	}
	if _, err := s.Decide("EP-01-H1", "reintentar", "motivo", "ana"); err == nil {
		t.Error("decidir sin repositorio")
	}
	if _, err := s.Restore("EP-01-H1", "c1", "motivo", "ana"); err == nil {
		t.Error("volver sin repositorio")
	}
}

func TestStudioShortcutFlag(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("escribe el .desktop de Linux")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	var out, errOut strings.Builder
	if code := studioCmd([]string{"-acceso-directo"}, &out, &errOut); code != 0 {
		t.Fatalf("%d %q", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "applications", "runeforge-studio.desktop")); err != nil {
		t.Fatal(err)
	}
}

func TestFetchLoopFollowsOpenProject(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var dirs []string
	roots := []string{"", "/a", "/b"}
	i := 0
	root := func() string {
		mu.Lock()
		defer mu.Unlock()
		r := roots[min(i, len(roots)-1)]
		i++
		return r
	}
	git := func(dir string, args ...string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		dirs = append(dirs, dir)
		if len(dirs) >= 2 {
			cancel()
		}
		return "", nil
	}
	done := make(chan struct{})
	go func() { fetchLoopWith(ctx, root, time.Millisecond, git); close(done) }()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(dirs[:2], ",") != "/a,/b" {
		t.Fatalf("sin proyecto no hace fetch, y después sigue al proyecto abierto: %v", dirs)
	}
}

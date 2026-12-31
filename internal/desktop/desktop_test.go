package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestFindWindowsPrefersEdge(t *testing.T) {
	e := env(map[string]string{`ProgramFiles(x86)`: `C:\Program Files (x86)`, "ProgramFiles": `C:\Program Files`})
	edge := filepath.Join(`C:\Program Files (x86)`, "Microsoft", "Edge", "Application", "msedge.exe")
	chrome := filepath.Join(`C:\Program Files`, "Google", "Chrome", "Application", "chrome.exe")
	have := map[string]bool{edge: true, chrome: true}
	noPath := func(string) (string, error) { return "", errors.New("no") }

	b, ok := Find("windows", e, func(p string) bool { return have[p] }, noPath)
	if !ok || b.Name != "Edge" || b.Path != edge {
		t.Fatalf("en Windows va primero Edge: %+v %v", b, ok)
	}
	delete(have, edge)
	if b, ok := Find("windows", e, func(p string) bool { return have[p] }, noPath); !ok || b.Name != "Chrome" {
		t.Fatalf("sin Edge, Chrome: %+v", b)
	}
	if b, ok := Find("windows", e, func(string) bool { return false }, func(n string) (string, error) {
		if n == "chrome.exe" {
			return `D:\portable\chrome.exe`, nil
		}
		return "", errors.New("no")
	}); !ok || b.Path != `D:\portable\chrome.exe` {
		t.Fatalf("también en el PATH: %+v", b)
	}
}

func TestFindOtherSystems(t *testing.T) {
	none := func(string) bool { return false }
	b, ok := Find("linux", env(nil), none, func(n string) (string, error) {
		if n == "chromium" {
			return "/usr/bin/chromium", nil
		}
		return "", errors.New("no")
	})
	if !ok || b.Name != "Chromium" {
		t.Fatalf("Linux: %+v", b)
	}
	mac := "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"
	if b, ok := Find("darwin", env(nil), func(p string) bool { return p == mac }, nil); !ok || b.Name != "Edge" {
		t.Fatalf("Mac: %+v", b)
	}
	if _, ok := Find("linux", env(nil), none, func(string) (string, error) { return "", errors.New("no") }); ok {
		t.Fatal("sin navegador")
	}
}

func TestAppArgsAndProfile(t *testing.T) {
	args := strings.Join(AppArgs("http://127.0.0.1:5000/", "/p"), " ")
	for _, want := range []string{"--app=http://127.0.0.1:5000/", "--user-data-dir=/p", "--no-first-run"} {
		if !strings.Contains(args, want) {
			t.Errorf("falta %s en %s", want, args)
		}
	}
	a, b := ProfileDir("/cfg", "/proyectos/a"), ProfileDir("/cfg", "/proyectos/b")
	if a == b || !strings.HasPrefix(a, filepath.Join("/cfg", "runeforge", "studio")) {
		t.Fatalf("un perfil por proyecto: %s %s", a, b)
	}
	if ProfileDir("/cfg", "/proyectos/a") != a {
		t.Fatal("el mismo proyecto usa el mismo perfil")
	}
}

func TestOpenDefault(t *testing.T) {
	for goos, want := range map[string]string{"windows": "rundll32", "darwin": "open", "linux": "xdg-open"} {
		if name, args := OpenDefault(goos, "http://x"); name != want || args[len(args)-1] != "http://x" {
			t.Errorf("%s: %s %v", goos, name, args)
		}
	}
}

func TestFileExistsAndDescribe(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "x")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !FileExists(f) || FileExists(dir) || FileExists(filepath.Join(dir, "no")) {
		t.Fatal("FileExists")
	}
	if !strings.Contains(Browser{Name: "Edge"}.Describe("http://x"), "ventana de Edge") {
		t.Fatal("Describe")
	}
}

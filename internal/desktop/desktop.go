// Package desktop abre Runeforge Studio como una ventana de aplicación: Edge
// o Chrome en modo app (sin pestañas ni barra de direcciones), con un perfil
// propio para que la ventana sea un proceso aparte y se sepa cuándo se cierra.
//
// No usa dependencias ni compila una vista web propia: Edge viene con
// Windows y Chrome está en casi todas las máquinas.
package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// Browser es un navegador que sabe abrir una URL en modo app.
type Browser struct {
	Name string // Edge, Chrome, Chromium o Brave
	Path string
}

type candidate struct {
	name  string
	paths []string // rutas absolutas o nombres que se buscan en el PATH
}

// candidates devuelve, por sistema, los navegadores que se prueban en orden:
// primero Edge en Windows (viene instalado), primero Chrome en los demás.
func candidates(goos string, env func(string) string) []candidate {
	switch goos {
	case "windows":
		var edge, chrome, brave []string
		for _, base := range []string{env("ProgramFiles(x86)"), env("ProgramFiles"), env("LocalAppData")} {
			if base == "" {
				continue
			}
			edge = append(edge, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
			chrome = append(chrome, filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
			brave = append(brave, filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
		}
		return []candidate{
			{"Edge", append(edge, "msedge.exe")},
			{"Chrome", append(chrome, "chrome.exe")},
			{"Brave", brave},
		}
	case "darwin":
		return []candidate{
			{"Chrome", []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}},
			{"Edge", []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}},
			{"Chromium", []string{"/Applications/Chromium.app/Contents/MacOS/Chromium"}},
			{"Brave", []string{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"}},
		}
	default:
		return []candidate{
			{"Chrome", []string{"google-chrome", "google-chrome-stable"}},
			{"Chromium", []string{"chromium", "chromium-browser"}},
			{"Edge", []string{"microsoft-edge", "microsoft-edge-stable"}},
			{"Brave", []string{"brave-browser"}},
		}
	}
}

// Find busca un navegador que sepa abrir el modo app. exists dice si una ruta
// absoluta existe; lookPath busca un nombre en el PATH.
func Find(goos string, env func(string) string, exists func(string) bool, lookPath func(string) (string, error)) (Browser, bool) {
	for _, c := range candidates(goos, env) {
		for _, p := range c.paths {
			if isAbs(p) {
				if exists(p) {
					return Browser{Name: c.name, Path: p}, true
				}
				continue
			}
			if found, err := lookPath(p); err == nil {
				return Browser{Name: c.name, Path: found}, true
			}
		}
	}
	return Browser{}, false
}

// isAbs reconoce rutas absolutas también con letra de unidad (C:\...), para
// que la búsqueda de Windows se pueda probar en cualquier sistema.
func isAbs(p string) bool {
	return filepath.IsAbs(p) || len(p) > 2 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// AppArgs son los argumentos para abrir url como ventana de aplicación con un
// perfil propio en profile.
func AppArgs(url, profile string) []string {
	return []string{
		"--app=" + url,
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--window-size=1440,900",
	}
}

// ProfileDir es la carpeta del perfil de la ventana para un proyecto: una por
// proyecto, así dos proyectos abren dos ventanas y cada perfil recuerda su
// tamaño.
func ProfileDir(configDir, root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(configDir, "runeforge", "studio", hex.EncodeToString(sum[:])[:16])
}

// OpenDefault devuelve el comando que abre url en el navegador por defecto,
// para cuando no hay un navegador con modo app.
func OpenDefault(goos, url string) (string, []string) {
	switch goos {
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		return "open", []string{url}
	default:
		return "xdg-open", []string{url}
	}
}

// FileExists dice si una ruta existe y no es una carpeta.
func FileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// Describe es una línea para la persona: con qué se abrió el panel.
func (b Browser) Describe(url string) string {
	return fmt.Sprintf("Runeforge Studio se abrió en una ventana de %s (%s).", b.Name, url)
}

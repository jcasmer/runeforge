package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// doubleClick atiende rune.exe abierto desde el Explorador: en vez de
// imprimir la ayuda y cerrar la consola, abre Runeforge Studio. El proyecto
// es la carpeta del ejecutable si tiene .rune; si no, el que elija la persona
// (con el último abierto como sugerencia). Ante un error, la consola espera
// un Enter para que se pueda leer.
type doubleClickEnv struct {
	cwd    string
	config string // carpeta de configuración del usuario
	pick   func(start string) string
	studio func(root string) int
	stdin  io.Reader
}

func isProject(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".rune"))
	return dir != "" && err == nil && info.IsDir()
}

func lastProjectFile(config string) string {
	return filepath.Join(config, "runeforge", "ultimo-proyecto.txt")
}

func doubleClick(env doubleClickEnv, stdout, stderr io.Writer) int {
	pause := func(code int) int {
		_, _ = fmt.Fprint(stdout, "\nPresiona Enter para cerrar.")
		_, _ = bufio.NewReader(env.stdin).ReadString('\n')
		return code
	}
	_, _ = fmt.Fprintln(stdout, "Runeforge Studio")

	root := ""
	if isProject(env.cwd) {
		root = env.cwd
	} else {
		last := ""
		if data, err := os.ReadFile(lastProjectFile(env.config)); err == nil {
			last = strings.TrimSpace(string(data))
		}
		_, _ = fmt.Fprintln(stdout, "Elige la carpeta del proyecto en la ventana que se abrió.")
		root = env.pick(last)
		if root == "" {
			_, _ = fmt.Fprintln(stdout, "No elegiste ninguna carpeta.")
			_, _ = fmt.Fprintln(stdout, "También puedes abrir un proyecto desde una terminal: rune.exe studio E:\\ruta\\del\\proyecto")
			return pause(1)
		}
	}
	if !isProject(root) {
		_, _ = fmt.Fprintf(stderr, "%s no tiene la carpeta .rune: no es un proyecto de Runeforge todavía.\n", root)
		_, _ = fmt.Fprintln(stderr, "Ábrelo con Claude Code y corre /rune:feature, o elige otra carpeta.")
		return pause(1)
	}
	if err := os.MkdirAll(filepath.Dir(lastProjectFile(env.config)), 0o755); err == nil {
		_ = os.WriteFile(lastProjectFile(env.config), []byte(root+"\n"), 0o644)
	}
	_, _ = fmt.Fprintf(stdout, "Proyecto: %s\nEsta consola se cierra sola cuando cierres la ventana del panel.\n", root)
	if code := env.studio(root); code != 0 {
		return pause(code)
	}
	return 0
}

// explorerLaunch arma el entorno real del doble clic: la carpeta del
// ejecutable, la configuración del usuario y el selector de carpetas.
func explorerLaunch(stdin io.Reader, stdout, stderr io.Writer, studio func([]string, io.Writer, io.Writer) int) int {
	cwd, _ := os.Getwd()
	if exe, err := os.Executable(); err == nil {
		cwd = filepath.Dir(exe)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		config = os.TempDir()
	}
	return doubleClick(doubleClickEnv{
		cwd: cwd, config: config, pick: pickFolder, stdin: stdin,
		studio: func(root string) int { return studio([]string{root}, stdout, stderr) },
	}, stdout, stderr)
}

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// doubleClick atiende rune.exe abierto desde el Explorador: en vez de
// imprimir la ayuda y cerrar la consola, abre Runeforge Studio. Si la carpeta
// del ejecutable es un proyecto, lo abre; si no, Studio arranca en la
// pantalla de inicio (recientes, abrir y nuevo proyecto). Ante un error, la
// consola espera un Enter para que se pueda leer.
type doubleClickEnv struct {
	cwd    string
	studio func(root string) int
	stdin  io.Reader
}

func doubleClick(env doubleClickEnv, stdout io.Writer) int {
	_, _ = fmt.Fprintln(stdout, "Runeforge Studio")
	_, _ = fmt.Fprintln(stdout, "Esta consola se cierra sola cuando cierres la ventana del panel.")
	code := env.studio(env.cwd)
	if code != 0 {
		_, _ = fmt.Fprint(stdout, "\nPresiona Enter para cerrar.")
		_, _ = bufio.NewReader(env.stdin).ReadString('\n')
	}
	return code
}

// explorerLaunch arma el entorno real del doble clic: la carpeta del
// ejecutable.
func explorerLaunch(stdin io.Reader, stdout, stderr io.Writer, studio func([]string, io.Writer, io.Writer) int) int {
	cwd, _ := os.Getwd()
	if exe, err := os.Executable(); err == nil {
		cwd = filepath.Dir(exe)
	}
	return doubleClick(doubleClickEnv{
		cwd: cwd, stdin: stdin,
		studio: func(root string) int { return studio([]string{root}, stdout, stderr) },
	}, stdout)
}

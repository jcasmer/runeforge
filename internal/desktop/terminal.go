package desktop

import (
	"errors"
	"fmt"
	"strings"
)

// Terminal abre una terminal en dir que corre argv (por ejemplo, claude con
// "/rune:historia EP-01-H2") y queda abierta al terminar, para que la persona
// vea todo y apruebe lo que el agente pida.
//
// La terminal se elige por sistema: Windows Terminal o cmd en Windows,
// Terminal en Mac y la que haya en Linux. lookPath busca un programa en el
// PATH.
func Terminal(goos, dir string, argv []string, lookPath func(string) (string, error)) (string, []string, error) {
	if len(argv) == 0 {
		return "", nil, errors.New("no hay nada que ejecutar")
	}
	for _, a := range append([]string{dir}, argv...) {
		if strings.ContainsAny(a, "\"\n\r") {
			return "", nil, fmt.Errorf("%q tiene comillas o saltos de línea: ábrelo a mano en una terminal", a)
		}
	}
	switch goos {
	case "windows":
		// cmd interpreta estos caracteres aunque vayan entre comillas, y
		// Windows Terminal usa ; para separar comandos.
		for _, a := range append([]string{dir}, argv...) {
			if strings.ContainsAny(a, "&|<>^%!;") {
				return "", nil, fmt.Errorf("%q tiene caracteres que cmd o Windows Terminal interpretan (&, |, <, >, ^, %%, !, ;): ábrelo a mano en una terminal", a)
			}
		}
		if _, err := lookPath("wt.exe"); err == nil {
			return "wt.exe", append([]string{"-d", dir, "--title", "Runeforge", "cmd", "/k"}, argv...), nil
		}
		return "cmd", append([]string{"/c", "start", "Runeforge", "/D", dir, "cmd", "/k"}, argv...), nil
	case "darwin":
		script := fmt.Sprintf(`tell application "Terminal" to do script "cd %s && %s"`, shellQuote(dir), shellJoin(argv))
		script = strings.ReplaceAll(script, `\`, `\\`)
		return "osascript", []string{"-e", script, "-e", `tell application "Terminal" to activate`}, nil
	default:
		line := "cd " + shellQuote(dir) + " && " + shellJoin(argv) + "; exec bash"
		for _, t := range []struct {
			name string
			args []string
		}{
			{"x-terminal-emulator", []string{"-e", "bash", "-lc", line}},
			{"gnome-terminal", []string{"--", "bash", "-lc", line}},
			{"konsole", []string{"-e", "bash", "-lc", line}},
			{"xfce4-terminal", []string{"-x", "bash", "-lc", line}},
			{"xterm", []string{"-e", "bash", "-lc", line}},
		} {
			if _, err := lookPath(t.name); err == nil {
				return t.name, t.args, nil
			}
		}
		return "", nil, errors.New("no encontré una terminal (gnome-terminal, konsole, xterm…)")
	}
}

// shellQuote pone un valor entre comillas simples para sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shellJoin(argv []string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = shellQuote(a)
	}
	return strings.Join(out, " ")
}

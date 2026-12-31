package desktop

import (
	"errors"
	"strings"
	"testing"
)

func has(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, x := range names {
			if x == n {
				return "/bin/" + n, nil
			}
		}
		return "", errors.New("no")
	}
}

func TestTerminalWindows(t *testing.T) {
	argv := []string{"claude", "/rune:historia EP-01-H2"}
	name, args, err := Terminal("windows", `E:\Proyectos\app`, argv, has("wt.exe"))
	if err != nil || name != "wt.exe" || strings.Join(args, "|") != `-d|E:\Proyectos\app|--title|Runeforge|cmd|/k|claude|/rune:historia EP-01-H2` {
		t.Fatalf("Windows Terminal: %s %v %v", name, args, err)
	}
	name, args, err = Terminal("windows", `E:\Proyectos\app`, argv, has())
	if err != nil || name != "cmd" || !strings.Contains(strings.Join(args, " "), `/D E:\Proyectos\app cmd /k claude`) {
		t.Fatalf("sin Windows Terminal, cmd: %s %v %v", name, args, err)
	}
	// ; separa comandos en Windows Terminal.
	for _, dir := range []string{`E:\A&B`, `E:\100%`, `E:\a"b`, `E:\a;b`} {
		if _, _, err := Terminal("windows", dir, argv, has()); err == nil {
			t.Errorf("%s debía rechazarse", dir)
		}
	}
}

func TestTerminalMacAndLinux(t *testing.T) {
	argv := []string{"claude", "/rune:epica EP-01"}
	name, args, err := Terminal("darwin", "/Users/juan/mi app", argv, has())
	if err != nil || name != "osascript" || !strings.Contains(args[1], `cd '/Users/juan/mi app' && 'claude' '/rune:epica EP-01'`) {
		t.Fatalf("Mac: %s %v %v", name, args, err)
	}
	name, args, err = Terminal("linux", "/home/juan/o'brien", argv, has("gnome-terminal"))
	if err != nil || name != "gnome-terminal" || !strings.Contains(args[len(args)-1], `cd '/home/juan/o'\''brien' && 'claude' '/rune:epica EP-01'; exec bash`) {
		t.Fatalf("Linux: %s %v %v", name, args, err)
	}
	if _, _, err := Terminal("linux", "/x", argv, has()); err == nil {
		t.Fatal("sin terminal")
	}
	if _, _, err := Terminal("linux", "/x", nil, has("xterm")); err == nil {
		t.Fatal("sin comando")
	}
	if _, _, err := Terminal("linux", "/x\n", argv, has("xterm")); err == nil {
		t.Fatal("salto de línea")
	}
}

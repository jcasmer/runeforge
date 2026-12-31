package desktop

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestICO(t *testing.T) {
	png := []byte("\x89PNG-fake")
	ico := ICO(png, 192)
	var hdr [3]uint16
	if err := binary.Read(bytes.NewReader(ico[:6]), binary.LittleEndian, &hdr); err != nil || hdr != [3]uint16{0, 1, 1} {
		t.Fatalf("encabezado: %v %v", hdr, err)
	}
	if ico[6] != 192 || !bytes.Equal(ico[22:], png) || binary.LittleEndian.Uint32(ico[14:18]) != uint32(len(png)) || binary.LittleEndian.Uint32(ico[18:22]) != 22 {
		t.Fatalf("entrada: % x", ico[:22])
	}
	if ICO(png, 256)[6] != 0 {
		t.Fatal("256 se escribe como 0")
	}
}

func TestWindowsShortcut(t *testing.T) {
	s := WindowsShortcut(`C:\tools\rune.exe`, `C:\Users\juan\AppData\Roaming`, `C:\Users\juan\AppData\Roaming`, `C:\Users\juan`, []byte("png"))
	env := strings.Join(s.Env, "\n")
	for _, want := range []string{`RUNE_EXE=C:\tools\rune.exe`, "RUNE_ICON=", "Runeforge Studio.lnk"} {
		if !strings.Contains(env, want) {
			t.Errorf("falta %q en %s", want, env)
		}
	}
	if s.Name != "powershell" || !strings.Contains(s.Args[2], "$l.Arguments = 'studio'") || strings.Contains(s.Args[2], `C:\tools`) {
		t.Fatalf("las rutas van por variables, no dentro del script: %v", s.Args)
	}
	if len(s.Where) != 2 || len(s.Files) != 1 {
		t.Fatalf("escritorio y menú Inicio, y el ícono: %+v", s)
	}
}

func TestLinuxShortcut(t *testing.T) {
	cfg, data := t.TempDir(), t.TempDir()
	s, err := LinuxShortcut("/usr/local/bin/rune", cfg, data, []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteFiles(); err != nil {
		t.Fatal(err)
	}
	entry, err := os.ReadFile(filepath.Join(data, "applications", "runeforge-studio.desktop"))
	if err != nil || !strings.Contains(string(entry), `Exec="/usr/local/bin/rune" studio`) || !strings.Contains(string(entry), "Icon="+filepath.Join(cfg, "runeforge", "runeforge.png")) {
		t.Fatalf("%v %s", err, entry)
	}
	if _, err := LinuxShortcut("/a\"b", cfg, data, nil); err == nil {
		t.Fatal("comillas en la ruta")
	}
	bad := Shortcut{Files: map[string][]byte{filepath.Join(cfg, "archivo", "x"): nil}}
	if err := os.WriteFile(filepath.Join(cfg, "archivo"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := bad.WriteFiles(); err == nil {
		t.Fatal("una carpeta que es un archivo")
	}
}

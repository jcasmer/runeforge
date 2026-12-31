package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ICO arma un ícono de Windows con una imagen PNG adentro, que Windows acepta
// desde Vista. size es el lado de la imagen en píxeles.
func ICO(png []byte, size int) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, [3]uint16{0, 1, 1}) // reservado, tipo ícono, una imagen
	side := byte(size)
	if size >= 256 {
		side = 0 // 0 significa 256
	}
	b.Write([]byte{side, side, 0, 0})                                          // ancho, alto, colores, reservado
	_ = binary.Write(&b, binary.LittleEndian, [2]uint16{1, 32})                // planos, bits por píxel
	_ = binary.Write(&b, binary.LittleEndian, [2]uint32{uint32(len(png)), 22}) // tamaño y posición de la imagen
	b.Write(png)
	return b.Bytes()
}

// Shortcut describe cómo crear el acceso directo de Runeforge Studio.
type Shortcut struct {
	Name string   // programa a ejecutar
	Args []string // sus argumentos
	Env  []string // variables extra (rutas, para no armarlas dentro de un script)
	// Files son archivos a escribir antes (ruta → contenido), como el ícono
	// o el .desktop de Linux.
	Files map[string][]byte
	Where []string // dónde queda, para contarle a la persona
}

// WindowsShortcut crea "Runeforge Studio.lnk" en el escritorio y en el menú
// Inicio con PowerShell, que viene con Windows. Las rutas van por variables
// de entorno para que comillas o espacios no rompan el script.
func WindowsShortcut(exe, configDir, appData, userProfile string, png []byte) Shortcut {
	icon := filepath.Join(configDir, "runeforge", "runeforge.ico")
	desktop := filepath.Join(userProfile, "Desktop", "Runeforge Studio.lnk")
	start := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Runeforge Studio.lnk")
	script := `$s = New-Object -ComObject WScript.Shell;` +
		`foreach ($p in @($env:RUNE_LNK_DESKTOP, $env:RUNE_LNK_START)) {` +
		`$l = $s.CreateShortcut($p); $l.TargetPath = $env:RUNE_EXE; $l.Arguments = 'studio';` +
		`$l.IconLocation = $env:RUNE_ICON; $l.Description = 'Runeforge Studio'; $l.Save() }`
	return Shortcut{
		Name:  "powershell",
		Args:  []string{"-NoProfile", "-Command", script},
		Env:   []string{"RUNE_EXE=" + exe, "RUNE_ICON=" + icon, "RUNE_LNK_DESKTOP=" + desktop, "RUNE_LNK_START=" + start},
		Files: map[string][]byte{icon: ICO(png, 192)},
		Where: []string{desktop, start},
	}
}

// LinuxShortcut deja Runeforge Studio en el menú de aplicaciones con un
// archivo .desktop.
func LinuxShortcut(exe, configDir, dataHome string, png []byte) (Shortcut, error) {
	if strings.ContainsAny(exe, "\"\n") {
		return Shortcut{}, errors.New("la ruta de rune tiene comillas o saltos de línea")
	}
	icon := filepath.Join(configDir, "runeforge", "runeforge.png")
	entry := filepath.Join(dataHome, "applications", "runeforge-studio.desktop")
	desktop := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Runeforge Studio\nComment=Panel del flujo de Runeforge\nExec=\"%s\" studio\nIcon=%s\nTerminal=false\nCategories=Development;\n", exe, icon)
	return Shortcut{Files: map[string][]byte{icon: png, entry: []byte(desktop)}, Where: []string{entry}}, nil
}

// WriteFiles escribe los archivos de un acceso directo.
func (s Shortcut) WriteFiles() error {
	for path, data := range s.Files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

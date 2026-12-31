package fuentes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jcasmer/runeforge/internal/spec"
)

// AddSource declara una fuente en project.yaml: una ruta que existe
// (relativa a la raíz del proyecto o absoluta) o mcp:<conector>. Crea
// project.yaml si todavía no existe y no toca las demás claves.
func AddSource(root, runeDir, src string) ([]string, error) {
	src = strings.TrimSpace(src)
	if err := checkSource(root, src); err != nil {
		return nil, err
	}
	list, err := Declared(runeDir)
	if err != nil {
		return nil, err
	}
	if slices.Contains(list, src) {
		return list, nil
	}
	list = append(list, src)
	return list, writeSources(runeDir, list)
}

// RemoveSource quita una fuente de project.yaml. No borra ningún archivo.
func RemoveSource(runeDir, src string) ([]string, error) {
	src = strings.TrimSpace(src)
	list, err := Declared(runeDir)
	if err != nil {
		return nil, err
	}
	i := slices.Index(list, src)
	if i < 0 {
		return nil, fmt.Errorf("%q no está en las fuentes", src)
	}
	list = slices.Delete(list, i, i+1)
	return list, writeSources(runeDir, list)
}

func checkSource(root, src string) error {
	switch {
	case src == "":
		return errors.New("la fuente está vacía")
	case strings.ContainsAny(src, "\"\n\r"):
		return errors.New("la ruta no puede tener comillas dobles ni saltos de línea")
	case strings.HasPrefix(src, "#"):
		return errors.New("la ruta no puede empezar con #")
	}
	if strings.HasPrefix(src, "mcp:") {
		_, err := spec.ProjectSources([]byte("fuentes:\n  - \"" + src + "\"\n"))
		return err
	}
	p := src
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("la ruta %s no existe en esta máquina", src)
	}
	return nil
}

// writeSources reescribe la clave fuentes de project.yaml como lista con
// "- elemento" entre comillas (así una ruta con comas o espacios no se
// parte) y deja el resto del archivo como estaba.
func writeSources(runeDir string, list []string) error {
	path := filepath.Join(runeDir, "project.yaml")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var out []string
	at := -1
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if strings.HasPrefix(l, "fuentes:") {
			at = len(out)
			// Salta los elementos de una lista "- elemento" que siga.
			for i+1 < len(lines) && strings.HasPrefix(strings.TrimLeft(lines[i+1], " \t"), "-") && strings.TrimLeft(lines[i+1], " \t") != lines[i+1] {
				i++
			}
			continue
		}
		out = append(out, l)
	}
	var block []string
	if len(list) > 0 {
		block = append(block, "fuentes:")
		for _, s := range list {
			block = append(block, "  - \""+s+"\"")
		}
	}
	if at < 0 {
		for len(out) > 0 && out[len(out)-1] == "" {
			out = out[:len(out)-1]
		}
		if len(block) > 0 && len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, block...)
		out = append(out, "")
	} else {
		out = append(out[:at], append(block, out[at:]...)...)
	}
	if err := os.MkdirAll(runeDir, 0o755); err != nil {
		return err
	}
	text := strings.Join(out, "\n")
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	// Lo que se escribe tiene que poder leerse de nuevo.
	if _, err := spec.ProjectSources([]byte(text)); err != nil {
		return fmt.Errorf("project.yaml quedaría inválido: %w", err)
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

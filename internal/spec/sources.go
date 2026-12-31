package spec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// SourcesDir es la carpeta del corpus dentro de .rune: lo que la etapa de
// recolección juntó para que el analista trabaje solo con eso.
const SourcesDir = "fuentes"

// SourcesIndex es el índice del corpus dentro de SourcesDir.
const SourcesIndex = "indice.json"

// Límites del corpus: el analista lo lee completo, así que no puede crecer
// sin control.
const (
	MaxSources      = 200
	MaxSummaryBytes = 20 * 1024
)

// Source es un documento del corpus: de dónde salió y su resumen.
type Source struct {
	ID      string `json:"id"`               // doc-01, minúsculas, números y guiones
	Titulo  string `json:"titulo"`           // nombre legible
	Origen  string `json:"origen"`           // ruta del archivo o mcp:<conector>:<documento>
	Resumen string `json:"resumen"`          // archivo del resumen: <id>.md
	SHA256  string `json:"sha256,omitempty"` // del original, si salió de un archivo preparado
}

type sourcesFile struct {
	Documentos []Source `json:"documentos"`
}

var (
	sourceID  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ParseSources lee indice.json con esquema estricto.
func ParseSources(data []byte) ([]Source, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f sourcesFile
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s inválido: %w", SourcesIndex, err)
	}
	return f.Documentos, nil
}

// CheckSources revisa la estructura del corpus en runeDir/fuentes: el índice,
// que cada resumen exista y no pase del límite, y que no haya archivos fuera
// del índice. Devuelve los archivos del corpus (ruta relativa a la carpeta y
// contenido) para que quien llama busque secretos, y todos los problemas.
func CheckSources(runeDir string) (map[string][]byte, []error) {
	dir := filepath.Join(runeDir, SourcesDir)
	data, err := readRegular(filepath.Join(dir, SourcesIndex))
	if errors.Is(err, os.ErrNotExist) {
		return nil, []error{fmt.Errorf("falta .rune/%s/%s", SourcesDir, SourcesIndex)}
	}
	if errors.Is(err, errNotRegular) {
		return nil, []error{fmt.Errorf("%s no es un archivo normal (¿un enlace simbólico?)", SourcesIndex)}
	}
	if err != nil {
		return nil, []error{err}
	}
	docs, err := ParseSources(data)
	if err != nil {
		return nil, []error{err}
	}

	var errs []error
	files := map[string][]byte{SourcesIndex: data}
	if len(docs) == 0 {
		errs = append(errs, errors.New("el índice no tiene documentos"))
	}
	if len(docs) > MaxSources {
		errs = append(errs, fmt.Errorf("el índice tiene %d documentos; el máximo es %d", len(docs), MaxSources))
	}
	seen := map[string]bool{}
	listed := map[string]bool{SourcesIndex: true} // archivos que el índice nombra
	for i, d := range docs {
		where := fmt.Sprintf("documento %d", i+1)
		if d.ID != "" {
			where = d.ID
		}
		switch {
		case !sourceID.MatchString(d.ID):
			errs = append(errs, fmt.Errorf("%s: id inválido %q (minúsculas, números y guiones, como doc-01)", where, d.ID))
			continue
		case seen[d.ID]:
			errs = append(errs, fmt.Errorf("%s: id repetido", where))
			continue
		}
		seen[d.ID] = true
		if strings.TrimSpace(d.Titulo) == "" {
			errs = append(errs, fmt.Errorf("%s: falta el título", where))
		}
		if strings.TrimSpace(d.Origen) == "" {
			errs = append(errs, fmt.Errorf("%s: falta el origen", where))
		}
		if d.SHA256 != "" && !sha256Hex.MatchString(d.SHA256) {
			errs = append(errs, fmt.Errorf("%s: sha256 inválido (64 caracteres hexadecimales en minúscula)", where))
		}
		if d.Resumen != d.ID+".md" {
			errs = append(errs, fmt.Errorf("%s: el resumen debe llamarse %s.md", where, d.ID))
			continue
		}
		listed[d.Resumen] = true
		body, err := readRegular(filepath.Join(dir, d.Resumen))
		switch {
		case errors.Is(err, errNotRegular):
			errs = append(errs, fmt.Errorf("%s: el resumen %s no es un archivo normal (¿un enlace simbólico?): el corpus tiene que estar completo dentro de .rune/fuentes", where, d.Resumen))
			continue
		case errors.Is(err, os.ErrNotExist):
			errs = append(errs, fmt.Errorf("%s: falta el resumen %s", where, d.Resumen))
			continue
		case err != nil:
			errs = append(errs, err)
			continue
		case len(bytes.TrimSpace(body)) == 0:
			errs = append(errs, fmt.Errorf("%s: el resumen está vacío", where))
		case len(body) > MaxSummaryBytes:
			errs = append(errs, fmt.Errorf("%s: el resumen pesa %d bytes; el máximo es %d", where, len(body), MaxSummaryBytes))
		}
		files[d.Resumen] = body
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return files, append(errs, err)
	}
	for _, e := range entries {
		if listed[e.Name()] {
			continue
		}
		kind := "archivo"
		if e.IsDir() {
			kind = "carpeta"
		}
		errs = append(errs, fmt.Errorf("%s %s no está en el índice: el corpus solo tiene el índice y los resúmenes", kind, e.Name()))
	}
	return files, errs
}

// SourcesText arma el corpus como un solo texto para revisarlo: el índice y
// cada resumen, en el orden del índice.
func SourcesText(runeDir string) (string, error) {
	dir := filepath.Join(runeDir, SourcesDir)
	data, err := os.ReadFile(filepath.Join(dir, SourcesIndex))
	if err != nil {
		return "", err
	}
	docs, err := ParseSources(data)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Corpus de la recolección: %d documento(s).\n", len(docs))
	for _, d := range docs {
		fmt.Fprintf(&b, "\n## %s: %s\nOrigen: %s\n\n", d.ID, d.Titulo, d.Origen)
		body, err := readRegular(filepath.Join(dir, filepath.Base(d.Resumen)))
		if err != nil {
			b.WriteString("(falta el resumen)\n")
			continue
		}
		b.Write(bytes.TrimSpace(body))
		b.WriteString("\n")
	}
	return b.String(), nil
}

var errNotRegular = errors.New("no es un archivo normal")

// readRegular lee un archivo solo si es un archivo normal: no sigue enlaces
// simbólicos, que sacarían la lectura fuera de la carpeta.
func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	return os.ReadFile(path)
}

// HashFiles calcula el hash estable de un conjunto de archivos (ruta con
// barras / y contenido): ordenados por ruta, cada uno con su ruta, su largo y
// su contenido. Cambiar, agregar o quitar un archivo cambia el hash.
func HashFiles(files map[string][]byte) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", n, len(files[n]))
		h.Write(files[n])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// dirHash calcula el hash de una carpeta con HashFiles. Un enlace simbólico
// o algo que no sea un archivo normal es un error.
func dirHash(dir string) (string, int, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := readRegular(p)
		if errors.Is(err, errNotRegular) {
			return fmt.Errorf("%s no es un archivo normal (¿un enlace simbólico?)", filepath.ToSlash(rel))
		}
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	return HashFiles(files), len(files), nil
}

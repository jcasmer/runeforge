// Package fuentes reúne el material de la etapa de recolección: la bandeja
// de entrada (.rune/entrada, fuera de git), las fuentes declaradas en
// project.yaml y la preparación que deja cada archivo listo para leer.
//
// La preparación es un paso fijo de rune, no del modelo: convierte Word y
// Excel a texto, deja PDF, imágenes y texto como están y rechaza lo que no
// se puede leer, siempre igual y con un motivo.
package fuentes

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/jcasmer/runeforge/internal/spec"
)

// InboxDir es la bandeja de entrada dentro de .rune. No va a git: los
// originales suelen ser pesados o confidenciales.
const InboxDir = "entrada"

// textDir guarda dentro de la bandeja el texto convertido de Word y Excel.
const textDir = ".texto"

// ManifestFile es el resultado de preparar, dentro de la bandeja.
const ManifestFile = "preparado.json"

// Límites de la preparación.
const (
	MaxFiles    = 200
	MaxFileSize = 30 << 20
)

// Estados de un archivo preparado.
const (
	Lista      = "lista"      // se lee tal cual (texto, PDF, imagen)
	Convertida = "convertida" // se convirtió a texto (Word, Excel)
	Rechazada  = "rechazada"  // no se puede leer; ver Motivo
)

// File es un archivo de las fuentes después de preparar.
type File struct {
	Origen string `json:"origen"`           // ruta del original
	Tipo   string `json:"tipo"`             // texto, pdf, imagen, word, excel, audio, otro
	Estado string `json:"estado"`           // lista, convertida o rechazada
	Leer   string `json:"leer,omitempty"`   // qué archivo lee el analista
	SHA256 string `json:"sha256,omitempty"` // del original
	Motivo string `json:"motivo,omitempty"` // por qué se rechazó
}

// Manifest es lo que dejó la última preparación.
type Manifest struct {
	Archivos   []File   `json:"archivos"`
	Conectores []string `json:"conectores,omitempty"` // fuentes mcp:, que lee el analista con el conector
	// Rutas de project.yaml que ninguna persona declaró con rune fuentes
	// agregar o en Studio: no se leen hasta que alguien las confirme.
	SinConfirmar []string `json:"sin_confirmar,omitempty"`
}

var kinds = map[string]string{
	".md": "texto", ".txt": "texto", ".csv": "texto", ".tsv": "texto", ".json": "texto", ".yaml": "texto", ".yml": "texto",
	".xml": "texto", ".html": "texto", ".htm": "texto", ".rst": "texto", ".adoc": "texto", ".sql": "texto", ".log": "texto",
	".go": "texto", ".py": "texto", ".ts": "texto", ".js": "texto", ".java": "texto", ".cs": "texto", ".vue": "texto",
	".pdf": "pdf",
	".png": "imagen", ".jpg": "imagen", ".jpeg": "imagen", ".gif": "imagen", ".webp": "imagen",
	".docx": "word", ".xlsx": "excel",
	".doc": "word-antiguo", ".xls": "excel-antiguo",
	".mp3": "audio", ".wav": "audio", ".m4a": "audio", ".ogg": "audio", ".flac": "audio",
	".mp4": "video", ".mov": "video", ".mkv": "video", ".webm": "video",
}

// Kind dice el tipo de un archivo por su extensión.
func Kind(name string) string {
	if k, ok := kinds[strings.ToLower(filepath.Ext(name))]; ok {
		return k
	}
	return "otro"
}

// Supported dice si un archivo se puede subir a la bandeja: los que la
// preparación sabe leer o convertir.
func Supported(name string) bool {
	switch Kind(name) {
	case "texto", "pdf", "imagen", "word", "excel":
		return true
	}
	return false
}

func rejectReason(kind string) string {
	switch kind {
	case "word-antiguo":
		return "formato .doc antiguo: guárdalo como .docx o PDF"
	case "excel-antiguo":
		return "formato .xls antiguo: guárdalo como .xlsx o CSV"
	case "audio", "video":
		return "audio y video todavía no se leen: agrega una transcripción en texto"
	default:
		return "formato que no se sabe leer: conviértelo a PDF, texto, .docx o .xlsx"
	}
}

// Prepare revisa la bandeja y las rutas declaradas en project.yaml, convierte
// lo que hace falta y deja el resultado en entrada/preparado.json. root es la
// raíz del proyecto, contra la que se resuelven las rutas relativas.
func Prepare(root, runeDir string) (Manifest, error) {
	inbox := filepath.Join(runeDir, InboxDir)
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		return Manifest{}, err
	}
	if err := EnsureIgnored(root, runeDir); err != nil {
		return Manifest{}, err
	}
	texts := filepath.Join(inbox, textDir)
	if err := os.RemoveAll(texts); err != nil {
		return Manifest{}, err
	}

	declared, err := Declared(runeDir)
	if err != nil {
		return Manifest{}, err
	}
	confirmed, err := Confirmed(runeDir)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	var sources []string
	for _, src := range declared {
		if slices.Contains(confirmed, src) {
			sources = append(sources, src)
		} else {
			m.SinConfirmar = append(m.SinConfirmar, src)
		}
	}
	files, err := collect(root, inbox, sources, &m)
	if err != nil {
		return Manifest{}, err
	}

	used := map[string]bool{}
	for _, p := range files {
		m.Archivos = append(m.Archivos, prepareFile(p, texts, used))
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	return m, os.WriteFile(filepath.Join(inbox, ManifestFile), append(data, '\n'), 0o644)
}

// collect junta los archivos de la bandeja y de las rutas declaradas, sin
// repetir y sin carpetas ocultas.
func collect(root, inbox string, sources []string, m *Manifest) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	errTooMany := fmt.Errorf("hay más de %d archivos en las fuentes: quita lo que no haga falta", MaxFiles)
	add := func(p string) error {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
		// El recorrido se corta apenas pasa el límite: una carpeta enorme
		// no se recorre entera.
		if len(out) > MaxFiles {
			return errTooMany
		}
		return nil
	}
	walk := func(dir string) error {
		return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if p != dir && strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || name == ManifestFile && filepath.Dir(p) == inbox {
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return nil // un enlace podría sacar la lectura fuera de la fuente
			}
			return add(p)
		})
	}
	if err := walk(inbox); err != nil {
		return nil, err
	}
	for _, src := range sources {
		if strings.HasPrefix(src, "mcp:") {
			m.Conectores = append(m.Conectores, src)
			continue
		}
		p := src
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		info, err := os.Lstat(strings.TrimRight(p, `/\`))
		if err != nil {
			return nil, fmt.Errorf("la fuente %s no existe: %w", src, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("la fuente %s es un enlace simbólico: declara la ruta real", src)
		}
		if info.IsDir() {
			if err := walk(p); err != nil {
				return nil, err
			}
		} else if err := add(p); err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

func prepareFile(p, texts string, used map[string]bool) File {
	f := File{Origen: p, Tipo: Kind(p)}
	// El tamaño se mira antes de leer: un archivo enorme no se carga.
	info, err := os.Stat(p)
	if err != nil {
		f.Estado, f.Motivo = Rechazada, "no se pudo leer: "+err.Error()
		return f
	}
	if info.Size() > MaxFileSize {
		f.Estado, f.Motivo = Rechazada, fmt.Sprintf("pesa %d MB; el máximo es %d MB", info.Size()>>20, MaxFileSize>>20)
		return f
	}
	data, err := os.ReadFile(p)
	if err != nil {
		f.Estado, f.Motivo = Rechazada, "no se pudo leer: "+err.Error()
		return f
	}
	sum := sha256.Sum256(data)
	f.SHA256 = hex.EncodeToString(sum[:])

	switch f.Tipo {
	case "texto", "pdf", "imagen":
		f.Estado, f.Leer = Lista, p
	case "word", "excel":
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			f.Estado, f.Motivo = Rechazada, "no se pudo abrir: el archivo está dañado o no es de Office"
			return f
		}
		var text string
		if f.Tipo == "word" {
			text, err = DocxText(zr)
		} else {
			text, err = XlsxText(zr)
		}
		if err != nil {
			f.Estado, f.Motivo = Rechazada, err.Error()
			return f
		}
		out := filepath.Join(texts, uniqueName(filepath.Base(p)+".txt", used))
		err = os.MkdirAll(texts, 0o755)
		if err == nil {
			err = os.WriteFile(out, []byte(text), 0o644)
		}
		if err != nil {
			f.Estado, f.Motivo = Rechazada, "no se pudo guardar el texto: "+err.Error()
			return f
		}
		f.Estado, f.Leer = Convertida, out
	default:
		f.Estado, f.Motivo = Rechazada, rejectReason(f.Tipo)
	}
	return f
}

func uniqueName(name string, used map[string]bool) string {
	out := name
	for i := 2; used[out]; i++ {
		out = fmt.Sprintf("%d-%s", i, name)
	}
	used[out] = true
	return out
}

// Declared devuelve las fuentes de project.yaml (vacío si no hay archivo).
func Declared(runeDir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(runeDir, "project.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return spec.ProjectSources(data)
}

// InboxFiles lista los archivos de la bandeja, sin el texto convertido ni el
// resultado de preparar.
func InboxFiles(runeDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(runeDir, InboxDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == ManifestFile {
			continue
		}
		out = append(out, e.Name())
	}
	return out, nil
}

// LoadManifest lee el resultado de la última preparación, si hay.
func LoadManifest(runeDir string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(runeDir, InboxDir, ManifestFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s inválido: %w", ManifestFile, err)
	}
	return &m, nil
}

var safeName = regexp.MustCompile(`[^\p{L}\p{N}._ -]+`)

// Upload guarda un archivo en la bandeja. Solo acepta formatos que la
// preparación sabe leer, limpia el nombre (sin carpetas ni caracteres raros)
// y no pisa uno existente. Devuelve el nombre con que quedó.
func Upload(root, runeDir, name string, data []byte) (string, error) {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.TrimSpace(safeName.ReplaceAllString(base, "_"))
	base = strings.TrimLeft(base, ".")
	if base == "" || base == "_" {
		return "", errors.New("nombre de archivo inválido")
	}
	if !Supported(base) {
		return "", fmt.Errorf("%s: %s", base, rejectReason(Kind(base)))
	}
	if len(data) == 0 {
		return "", fmt.Errorf("%s está vacío", base)
	}
	if len(data) > MaxFileSize {
		return "", fmt.Errorf("%s pesa %d MB; el máximo es %d MB", base, len(data)>>20, MaxFileSize>>20)
	}
	inbox := filepath.Join(runeDir, InboxDir)
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		return "", err
	}
	if err := EnsureIgnored(root, runeDir); err != nil {
		return "", err
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	out := base
	for i := 2; ; i++ {
		f, err := os.OpenFile(filepath.Join(inbox, out), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			out = fmt.Sprintf("%s-%d%s", stem, i, ext)
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			return "", err
		}
		return out, f.Close()
	}
}

// EnsureIgnored agrega al .gitignore del proyecto lo que nunca va al
// repositorio: la bandeja con los originales de la recolección y los
// temporales que deja una escritura atómica interrumpida en .rune/. No repite
// una regla que ya está, aunque esté escrita con o sin "/" al inicio o al
// final.
func EnsureIgnored(root, runeDir string) error {
	rel, err := filepath.Rel(root, runeDir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil // .rune está fuera del proyecto: no hay qué ignorar
	}
	rel = filepath.ToSlash(rel)
	rules := []struct{ line, comment string }{
		{rel + "/" + InboxDir + "/", "Originales de la recolección de Runeforge: no van al repositorio."},
		{rel + "/.*.tmp", "Temporales de Runeforge que deja una escritura interrumpida."},
	}
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(l), "/"), "/")
		have[l] = true
	}
	changed := false
	for _, r := range rules {
		if have[strings.TrimSuffix(r.line, "/")] {
			continue
		}
		if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
			data = append(data, '\n')
		}
		data = append(data, []byte("# "+r.comment+"\n"+r.line+"\n")...)
		changed = true
	}
	if !changed {
		return nil
	}
	return os.WriteFile(path, data, 0o644)
}

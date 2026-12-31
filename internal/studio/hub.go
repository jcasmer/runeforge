package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jcasmer/runeforge/internal/fuentes"
	"github.com/jcasmer/runeforge/internal/spec"
)

// MaxRecent es cuántos proyectos recientes recuerda la pantalla de inicio.
const MaxRecent = 10

// Recent es un proyecto abierto antes.
type Recent struct {
	Ruta    string    `json:"ruta"`
	Nombre  string    `json:"nombre"`
	Abierto time.Time `json:"abierto"`
	Existe  bool      `json:"existe"` // la carpeta sigue teniendo .rune
}

// Home es lo que muestra la pantalla de inicio.
type Home struct {
	Proyecto  string   `json:"proyecto,omitempty"` // ruta del proyecto abierto
	Recientes []Recent `json:"recientes"`
	Selector  bool     `json:"selector"` // hay un selector de carpetas nativo
	Token     string   `json:"token"`
}

// Hub sirve Runeforge Studio sin un proyecto fijo: una pantalla de inicio
// para abrir uno reciente, abrir una carpeta o crear un proyecto nuevo, y el
// panel del proyecto abierto. Lo usa rune studio.
type Hub struct {
	Files      fs.FS
	Token      string
	RecentFile string // donde se guardan los recientes
	// Project arma el panel de un proyecto. Recibe la raíz y el token.
	Project func(root, token string) http.Handler
	// Pick muestra un selector de carpetas nativo; nil si no hay.
	Pick func(start string) string

	mu      sync.Mutex
	root    string
	handler http.Handler
}

// Open abre el proyecto de root: tiene que tener la carpeta .rune.
func (h *Hub) Open(root string) error {
	abs, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return err
	}
	if !IsProject(abs) {
		return fmt.Errorf("%s no tiene la carpeta .rune: no es un proyecto de Runeforge. Créalo con \"Nuevo proyecto\"", abs)
	}
	handler := h.Project(abs, h.Token)
	h.mu.Lock()
	h.root, h.handler = abs, handler
	h.mu.Unlock()
	return h.remember(abs)
}

// Root devuelve el proyecto abierto, o "".
func (h *Hub) Root() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.root
}

// IsProject dice si dir es un proyecto de Runeforge: tiene la carpeta .rune.
func IsProject(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".rune"))
	return dir != "" && err == nil && info.IsDir()
}

// InitProject crea un proyecto de Runeforge en root: la carpeta (si create y
// no existe) y .rune/ con un project.yaml mínimo, que la planeación completa.
// No toca un proyecto que ya existe.
func InitProject(root string, create bool) (string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil || strings.TrimSpace(root) == "" {
		return "", errors.New("indica la carpeta del proyecto")
	}
	info, err := os.Stat(abs)
	switch {
	case errors.Is(err, os.ErrNotExist) && create:
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return "", err
		}
	case errors.Is(err, os.ErrNotExist):
		return "", fmt.Errorf("la carpeta %s no existe", abs)
	case err != nil:
		return "", err
	case !info.IsDir():
		return "", fmt.Errorf("%s no es una carpeta", abs)
	}
	if IsProject(abs) {
		return abs, nil
	}
	runeDir := filepath.Join(abs, ".rune")
	if err := os.MkdirAll(runeDir, 0o755); err != nil {
		return "", err
	}
	yaml := "# Configuración del proyecto para Runeforge.\n" +
		"# /rune:feature la completa con los comandos de la arquitectura aprobada.\n" +
		"# Las fuentes se agregan desde Runeforge Studio o con rune fuentes agregar.\n"
	if err := os.WriteFile(filepath.Join(runeDir, "project.yaml"), []byte(yaml), 0o644); err != nil {
		return "", err
	}
	if err := fuentes.EnsureIgnored(abs, runeDir); err != nil {
		return "", err
	}
	return abs, nil
}

func (h *Hub) loadRecent() []Recent {
	var list []Recent
	data, err := os.ReadFile(h.RecentFile)
	if err != nil || json.Unmarshal(data, &list) != nil {
		return []Recent{}
	}
	for i := range list {
		list[i].Existe = IsProject(list[i].Ruta)
	}
	return list
}

func (h *Hub) remember(root string) error {
	if h.RecentFile == "" {
		return nil
	}
	list := []Recent{{Ruta: root, Nombre: filepath.Base(root), Abierto: time.Now().UTC()}}
	for _, r := range h.loadRecent() {
		if r.Ruta != root && len(list) < MaxRecent {
			r.Existe = false // se calcula al leer
			list = append(list, r)
		}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(h.RecentFile), 0o755); err != nil {
		return err
	}
	return spec.WriteFileAtomic(h.RecentFile, append(data, '\n'), 0o644)
}

func (h *Hub) forget(root string) error {
	if h.RecentFile == "" {
		return nil
	}
	var keep []Recent
	for _, r := range h.loadRecent() {
		if r.Ruta != root {
			keep = append(keep, r)
		}
	}
	if keep == nil {
		keep = []Recent{}
	}
	data, err := json.MarshalIndent(keep, "", "  ")
	if err != nil {
		return err
	}
	return spec.WriteFileAtomic(h.RecentFile, append(data, '\n'), 0o644)
}

// Handler devuelve el http.Handler de Studio con pantalla de inicio.
func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/inicio", h.home)
	mux.HandleFunc("/api/inicio/abrir", h.open)
	mux.HandleFunc("/api/inicio/nuevo", h.create)
	mux.HandleFunc("/api/inicio/elegir", h.pick)
	mux.HandleFunc("/api/inicio/cerrar", h.closeProject)
	mux.HandleFunc("/api/inicio/olvidar", h.forgetRecent)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		handler := h.handler
		h.mu.Unlock()
		if handler == nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "no hay un proyecto abierto"})
			return
		}
		handler.ServeHTTP(w, r)
	})
	mux.Handle("/", http.FileServer(http.FS(h.Files)))
	return localOnly(mux)
}

func (h *Hub) home(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "solo GET", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, Home{Proyecto: h.Root(), Recientes: h.loadRecent(), Selector: h.Pick != nil, Token: h.Token})
}

func (h *Hub) open(w http.ResponseWriter, r *http.Request) {
	if !checkWrite(w, r, h.Token, true) {
		return
	}
	var req struct {
		Ruta string `json:"ruta"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := h.Open(req.Ruta); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": "Proyecto abierto: " + filepath.Base(h.Root())})
}

func (h *Hub) create(w http.ResponseWriter, r *http.Request) {
	if !checkWrite(w, r, h.Token, true) {
		return
	}
	var req struct {
		Ruta  string `json:"ruta"`
		Crear bool   `json:"crear"` // crear la carpeta si no existe
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	root, err := InitProject(req.Ruta, req.Crear)
	if err == nil {
		err = h.Open(root)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": "Proyecto listo en " + root})
}

func (h *Hub) pick(w http.ResponseWriter, r *http.Request) {
	if !checkWrite(w, r, h.Token, true) {
		return
	}
	var req struct {
		Desde string `json:"desde"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if h.Pick == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "no hay selector de carpetas en este sistema: escribe la ruta"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ruta": h.Pick(req.Desde)})
}

func (h *Hub) closeProject(w http.ResponseWriter, r *http.Request) {
	if !checkWrite(w, r, h.Token, true) {
		return
	}
	var req struct{}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.mu.Lock()
	h.root, h.handler = "", nil
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": "Proyecto cerrado"})
}

func (h *Hub) forgetRecent(w http.ResponseWriter, r *http.Request) {
	if !checkWrite(w, r, h.Token, true) {
		return
	}
	var req struct {
		Ruta string `json:"ruta"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := h.forget(req.Ruta); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": "Quitado de los recientes"})
}

package studio

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"path/filepath"

	"github.com/jcasmer/runeforge/internal/fuentes"
)

// SourcesView es lo que el panel muestra de la recolección: las rutas
// declaradas, los archivos de la bandeja y el resultado de preparar.
type SourcesView struct {
	Declaradas []string          `json:"declaradas"`
	Bandeja    []string          `json:"bandeja"`
	Preparado  *fuentes.Manifest `json:"preparado,omitempty"`
}

func sourcesView(runeDir string, avisos *[]string) *SourcesView {
	v := &SourcesView{Declaradas: []string{}, Bandeja: []string{}}
	if d, err := fuentes.Declared(runeDir); err == nil && d != nil {
		v.Declaradas = d
	}
	if b, err := fuentes.InboxFiles(runeDir); err != nil {
		*avisos = append(*avisos, err.Error())
	} else if b != nil {
		v.Bandeja = b
	}
	m, err := fuentes.LoadManifest(runeDir)
	if err != nil {
		*avisos = append(*avisos, err.Error())
	}
	v.Preparado = m
	return v
}

// uploadLimit deja pasar un archivo del tamaño máximo en base64.
const uploadLimit = fuentes.MaxFileSize/3*4 + 64<<10

func (s Server) root() string { return filepath.Dir(s.RuneDir) }

func (s Server) uploadSource(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	var req struct {
		Nombre    string `json:"nombre"`
		Contenido string `json:"contenido"` // base64
	}
	if err := decodeJSONLimit(r, &req, uploadLimit); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "archivo demasiado grande o cuerpo inválido"})
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.Contenido)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "el contenido debe ir en base64"})
		return
	}
	name, err := fuentes.Upload(s.root(), s.RuneDir, req.Nombre, data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": fmt.Sprintf("%s quedó en la bandeja", name)})
}

func (s Server) sourcePath(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	var req struct {
		Accion string `json:"accion"` // agregar o quitar
		Fuente string `json:"fuente"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var err error
	var msg string
	switch req.Accion {
	case "agregar":
		_, err = fuentes.AddSource(s.root(), s.RuneDir, req.Fuente)
		msg = req.Fuente + " quedó en las fuentes de project.yaml"
	case "quitar":
		_, err = fuentes.RemoveSource(s.RuneDir, req.Fuente)
		msg = req.Fuente + " salió de las fuentes"
	default:
		err = fmt.Errorf("acción desconocida %q: agregar o quitar", req.Accion)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": msg})
}

func (s Server) prepareSources(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	var req struct{}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	m, err := fuentes.Prepare(s.root(), s.RuneDir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	listos, rechazados := 0, 0
	for _, f := range m.Archivos {
		if f.Estado == fuentes.Rechazada {
			rechazados++
		} else {
			listos++
		}
	}
	msg := fmt.Sprintf("%d archivo(s) listos para leer, %d rechazado(s)", listos, rechazados)
	if n := len(m.SinConfirmar); n > 0 {
		msg += fmt.Sprintf(", %d sin confirmar: agrégalas aquí para que se lean", n)
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": msg})
}

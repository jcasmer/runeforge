package studio

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jcasmer/runeforge/internal/human"
	"github.com/jcasmer/runeforge/internal/spec"
)

//go:embed web
var webFiles embed.FS

// Web devuelve los archivos del panel: index.html, app.js y vendor/.
func Web() fs.FS {
	sub, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err) // la carpeta está embebida; no puede faltar
	}
	return sub
}

// Server sirve el panel y su API.
type Server struct {
	Build    func() (State, error)
	Interval time.Duration // cada cuánto revisa cambios para /api/events
	Files    fs.FS

	// Acciones de una persona. Sin Token, el panel solo lee.
	RuneDir string
	Token   string        // secreto de la sesión: lo exige cada acción
	Who     func() string // quién aprueba o decide
	// Decide aplica una decisión sobre una historia. Sin él, se escribe en
	// RuneDir. rune ui usa DecideOnStoryBranch.
	Decide func(id, decision, motivo, por string) (string, error)
	// Restore vuelve una historia a un checkpoint. Sin él, no se ofrece.
	Restore func(id, nombre, motivo, por string) (string, error)
	// Run abre una terminal en el proyecto con el agente corriendo prompt
	// (por ejemplo "/rune:historia EP-01-H2"). Sin él, no se ofrece.
	Run func(prompt string) error
}

// NewToken genera el secreto de una sesión del panel.
func NewToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Handler devuelve el http.Handler del panel.
func (s Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.state)
	mux.HandleFunc("/api/events", s.events)
	mux.HandleFunc("/api/doc", s.doc)
	mux.HandleFunc("/api/approve", s.approve)
	mux.HandleFunc("/api/decide", s.decide)
	mux.HandleFunc("/api/restore", s.restore)
	mux.HandleFunc("/api/ejecutar", s.execute)
	mux.HandleFunc("/api/fuentes/subir", s.uploadSource)
	mux.HandleFunc("/api/fuentes/ruta", s.sourcePath)
	mux.HandleFunc("/api/fuentes/preparar", s.prepareSources)
	mux.Handle("/", http.FileServer(http.FS(s.Files)))
	return localOnly(mux)
}

// localOnly rechaza peticiones cuyo Host no es local. El panel escucha en
// 127.0.0.1, pero sin esto una página web cualquiera podría leerlo apuntando
// un dominio suyo a 127.0.0.1 (DNS rebinding).
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			http.Error(w, "Runeforge Studio solo atiende peticiones locales", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Todo sale del binario: nada de terceros. 'unsafe-eval' lo pide el
		// compilador de plantillas de Vue en el navegador.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s Server) state(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "solo GET", http.StatusMethodNotAllowed)
		return
	}
	data, err := s.stateJSON()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s Server) stateJSON() ([]byte, error) {
	st, err := s.buildState()
	if err != nil {
		return nil, err
	}
	return json.Marshal(st)
}

// buildState arma el estado con lo que agrega el servidor (token y si puede
// ejecutar). Lo usan /api/state y las actualizaciones en vivo, para que las
// dos respuestas sean iguales.
func (s Server) buildState() (State, error) {
	st, err := s.Build()
	if err != nil {
		return st, err
	}
	st.Token = s.Token
	st.Ejecutar = s.Run != nil
	return st, nil
}

// doc devuelve el texto de un documento que se aprueba, para leerlo antes
// de aprobarlo. Solo los de spec.Stages: nada de rutas arbitrarias.
func (s Server) doc(w http.ResponseWriter, r *http.Request) {
	etapa := r.URL.Query().Get("etapa")
	file, ok := spec.StageFile(etapa)
	if r.Method != http.MethodGet || !ok || s.RuneDir == "" {
		http.Error(w, "documento desconocido", http.StatusNotFound)
		return
	}
	text, err := spec.DocText(s.RuneDir, etapa)
	if err != nil {
		http.Error(w, "todavía no existe .rune/"+file, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(text))
}

// allowWrite revisa que una acción venga del propio panel: POST con JSON,
// Origin local igual al Host y el token de la sesión. Una página de otro
// sitio no puede leer el token ni mandar JSON sin un preflight que el panel
// no autoriza.
func (s Server) allowWrite(w http.ResponseWriter, r *http.Request) bool {
	return checkWrite(w, r, s.Token, s.RuneDir != "")
}

// checkWrite es la revisión de allowWrite con el token dado: también la usa
// la pantalla de inicio, que no tiene un proyecto abierto.
func checkWrite(w http.ResponseWriter, r *http.Request, token string, writable bool) bool {
	fail := func(code int, msg string) bool {
		writeJSON(w, code, map[string]string{"error": msg})
		return false
	}
	if token == "" || !writable {
		return fail(http.StatusForbidden, "este panel es de solo lectura")
	}
	if r.Method != http.MethodPost {
		return fail(http.StatusMethodNotAllowed, "solo POST")
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return fail(http.StatusUnsupportedMediaType, "el cuerpo debe ser JSON")
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Host == "" || origin.Host != r.Host {
		return fail(http.StatusForbidden, "la acción debe venir del propio panel")
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Rune-Token")), []byte(token)) != 1 {
		return fail(http.StatusForbidden, "token de sesión inválido: recarga el panel")
	}
	return true
}

func (s Server) who() string {
	if s.Who != nil {
		return s.Who()
	}
	return "desconocido"
}

func (s Server) approve(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	var req struct {
		Etapa string `json:"etapa"`
		Nota  string `json:"nota"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a, err := human.Approve(s.RuneDir, req.Etapa, s.who(), req.Nota)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": fmt.Sprintf("%s aprobado por %s", stageTitle(req.Etapa), a.Por)})
}

func (s Server) decide(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	var req struct {
		ID       string `json:"id"`
		Decision string `json:"decision"`
		Motivo   string `json:"motivo"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	decide := s.Decide
	if decide == nil {
		decide = func(id, decision, motivo, por string) (string, error) {
			if _, err := human.Decide(s.RuneDir, id, decision, motivo, por); err != nil {
				return "", err
			}
			return fmt.Sprintf("%s: decisión guardada. Haz commit y push para que GitHub la vea.", id), nil
		}
	}
	msg, err := decide(req.ID, req.Decision, req.Motivo, s.who())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": msg})
}

func (s Server) restore(w http.ResponseWriter, r *http.Request) {
	if !s.allowWrite(w, r) {
		return
	}
	if s.Restore == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "este panel no puede volver a checkpoints"})
		return
	}
	var req struct {
		ID     string `json:"id"`
		Nombre string `json:"nombre"`
		Motivo string `json:"motivo"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	msg, err := s.Restore(req.ID, req.Nombre, req.Motivo, s.who())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": msg})
}

func stageTitle(etapa string) string {
	if stage, feature, ok := strings.Cut(etapa, "/"); ok {
		if stage == "prd" {
			return "PRD de " + feature
		}
		return "Cambios de arquitectura de " + feature
	}
	switch etapa {
	case "prd":
		return "PRD"
	case "fuentes":
		return "Fuentes"
	case "dominio":
		return "Dominio"
	}
	return "Arquitectura"
}

func decodeJSON(r *http.Request, v any) error {
	return decodeJSONLimit(r, v, 64<<10)
}

func decodeJSONLimit(r *http.Request, v any, limit int64) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("cuerpo inválido: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// events manda un evento "estado" cada vez que el estado cambia (sin contar
// la hora de actualización) y un comentario cada ciclo para mantener viva la
// conexión.
func (s Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "el servidor no permite streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")

	interval := s.Interval
	if interval <= 0 {
		interval = 3 * time.Second
	}
	var last [32]byte
	send := func() {
		st, err := s.buildState()
		if err != nil {
			_, _ = fmt.Fprintf(w, "event: error\ndata: %q\n\n", err.Error())
			flusher.Flush()
			return
		}
		stamp := st.Actualizado
		st.Actualizado = time.Time{}
		stable, _ := json.Marshal(st)
		sum := sha256.Sum256(stable)
		if sum == last {
			_, _ = fmt.Fprint(w, ": sin cambios\n\n")
			flusher.Flush()
			return
		}
		last = sum
		st.Actualizado = stamp
		data, _ := json.Marshal(st)
		_, _ = fmt.Fprintf(w, "event: estado\ndata: %s\n\n", data)
		flusher.Flush()
	}

	send()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

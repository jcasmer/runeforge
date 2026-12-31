package studio

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"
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
}

// Handler devuelve el http.Handler del panel.
func (s Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.state)
	mux.HandleFunc("/api/events", s.events)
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
	st, err := s.Build()
	if err != nil {
		return nil, err
	}
	return json.Marshal(st)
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
		st, err := s.Build()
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

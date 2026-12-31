package studio

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jcasmer/runeforge/internal/human"
	"github.com/jcasmer/runeforge/internal/spec"
)

func TestStageOf(t *testing.T) {
	open := &PR{State: "OPEN"}
	merged := &PR{State: "MERGED"}
	decision := &PR{State: "OPEN", Decision: true}
	st := func(pasa bool, intentos, extra int, estado string) spec.Story {
		return spec.Story{Pasa: pasa, Intentos: intentos, Extra: extra, Estado: estado}
	}
	tests := []struct {
		name      string
		story     spec.Story
		hasBranch bool
		pr        *PR
		want      Stage
	}{
		{"sin nada", st(false, 0, 0, ""), false, nil, StagePending},
		{"con rama", st(false, 0, 0, ""), true, nil, StageWorking},
		{"con un intento", st(false, 1, 0, ""), true, nil, StageWorking},
		{"PR abierto", st(false, 1, 0, ""), true, open, StageReview},
		{"tope de intentos", st(false, 3, 0, ""), true, open, StageDecision},
		{"tope ampliado con intento libre", st(false, 3, 1, ""), true, open, StageReview},
		{"etiqueta needs-decision", st(false, 2, 0, ""), true, decision, StageDecision},
		{"para replanear", st(false, 1, 0, "replanear"), true, nil, StageDecision},
		{"descartada", st(false, 1, 0, "descartada"), true, open, StageDone},
		{"pasó aunque el PR siga abierto", st(true, 2, 0, ""), true, open, StageDone},
		{"PR mergeado", st(false, 1, 0, ""), true, merged, StageDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stageOf(tt.story, tt.hasBranch, tt.pr); got != tt.want {
				t.Fatalf("etapa %q, se esperaba %q", got, tt.want)
			}
		})
	}
}

func TestDecisionsFor(t *testing.T) {
	tests := []struct {
		name  string
		story spec.Story
		want  string
	}{
		{"pasó", spec.Story{Pasa: true, Intentos: 1}, ""},
		{"en curso", spec.Story{Intentos: 1}, "replanear,descartar"},
		{"en el tope", spec.Story{Intentos: 3}, "otro-intento,replanear,descartar"},
		{"sin extra disponible", spec.Story{Intentos: 6, Extra: 3}, "replanear,descartar"},
		{"para replanear", spec.Story{Intentos: 2, Estado: "replanear"}, "reactivar,descartar"},
		{"descartada", spec.Story{Intentos: 2, Estado: "descartada"}, "reactivar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(decisionsFor(tt.story), ","); got != tt.want {
				t.Fatalf("decisiones %q, se esperaban %q", got, tt.want)
			}
		})
	}
}

const storiesMain = `{"historias":[
 {"id":"EP-01-H1","epica":"EP-01","titulo":"Uno","criterios":["c"],"pasa":false,"intentos":0},
 {"id":"EP-01-H2","epica":"EP-01","titulo":"Dos","criterios":["c"],"pasa":false,"intentos":0},
 {"id":"EP-01-H3","epica":"EP-01","titulo":"Tres","criterios":["c"],"pasa":false,"intentos":0},
 {"id":"EP-01-H4","epica":"EP-01","titulo":"Cuatro","criterios":["c"],"pasa":false,"intentos":0}
]}`

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeGit responde como git a partir de un mapa de archivos por rama.
func fakeGit(current string, branches []string, files map[string]string) Runner {
	return func(dir string, args ...string) (string, error) {
		switch args[0] {
		case "symbolic-ref":
			return current + "\n", nil
		case "for-each-ref":
			return strings.Join(branches, "\n") + "\n", nil
		case "show":
			if v, ok := files[args[1]]; ok {
				return v, nil
			}
			return "", errors.New("no existe")
		}
		return "", errors.New("comando no esperado")
	}
}

func TestBuild(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "epics", "EP-01.md"), "---\nid: EP-01\ntitulo: Pagos\nskills: [go-hexagonal]\nhooks: []\nlisto_cuando:\n  - x\n---\n")
	// H3 es la rama actual: su registro sale del árbol de trabajo, sin commit.
	mustWrite(t, filepath.Join(root, ".rune", "runs", "EP-01-H3.jsonl"), `{"fecha":"2026-12-31T10:00:00Z","historia":"EP-01-H3","tipo":"bloqueo","hook":"guard-edit"}`+"\n")
	mustWrite(t, filepath.Join(root, ".rune", "runs", "general.jsonl"), `{"fecha":"2026-12-31T10:00:00Z","tipo":"bloqueo","hook":"guard-bash"}`+"\n")

	storiesH1 := strings.Replace(storiesMain, `"titulo":"Uno","criterios":["c"],"pasa":false,"intentos":0`, `"titulo":"Uno","criterios":["c"],"pasa":true,"intentos":2`, 1)
	git := fakeGit("feat/ep-01-h3", []string{"feat/ep-01-h1", "origin/feat/ep-01-h1", "origin/feat/ep-01-h2", "feat/ep-01-h3"}, map[string]string{
		"feat/ep-01-h1:.rune/stories.json":               storiesH1,
		"feat/ep-01-h1:.rune/runs/EP-01-H1.jsonl":        `{"fecha":"2026-12-31T10:05:00Z","historia":"EP-01-H1","tipo":"corrida","costo_usd":0.5,"turnos":10}` + "\n" + `{"fecha":"2026-12-31T10:01:00Z","historia":"EP-01-H1","tipo":"intento","pasa":true,"intento":2}` + "\n",
		"origin/feat/ep-01-h2:.rune/stories.json":        storiesMain,
		"origin/feat/ep-01-h2:.rune/runs/EP-01-H2.jsonl": "esto no es json\n",
	})
	gh := func(dir string, args ...string) (string, error) {
		return `[{"number":7,"url":"https://github.com/x/y/pull/7","state":"OPEN","isDraft":false,"headRefName":"feat/ep-01-h2","labels":[]},
		         {"number":3,"url":"https://github.com/x/y/pull/3","state":"CLOSED","isDraft":false,"headRefName":"feat/ep-01-h2","labels":[]},
		         {"number":9,"url":"https://github.com/x/y/pull/9","state":"OPEN","isDraft":false,"headRefName":"fix/otra","labels":[]}]`, nil
	}
	fixed := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	st, err := Build(Options{Root: root, Git: git, GH: gh, Now: func() time.Time { return fixed }})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]StoryView{}
	for _, h := range st.Historias {
		by[h.ID] = h
	}

	h1 := by["EP-01-H1"]
	if h1.Stage != StageDone || !h1.Pasa || h1.Intentos != 2 || h1.Branch != "feat/ep-01-h1" {
		t.Errorf("H1 debe leerse de su rama local (no de origin) y estar lista: %+v", h1)
	}
	if len(h1.Eventos) != 2 || h1.Eventos[0].Tipo != "intento" || h1.Resumen.CostoUSD != 0.5 {
		t.Errorf("H1: eventos ordenados por fecha y resumen con costo: %+v", h1)
	}
	h2 := by["EP-01-H2"]
	if h2.Stage != StageReview || h2.PR == nil || h2.PR.Number != 7 || h2.Branch != "origin/feat/ep-01-h2" {
		t.Errorf("H2: rama de origin y el PR más reciente abierto: %+v", h2)
	}
	h3 := by["EP-01-H3"]
	if h3.Stage != StageWorking || h3.Resumen.Bloqueos["guard-edit"] != 1 {
		t.Errorf("H3: la rama actual se lee del árbol de trabajo: %+v", h3)
	}
	if by["EP-01-H4"].Stage != StagePending {
		t.Errorf("H4 sin rama está pendiente: %+v", by["EP-01-H4"])
	}
	if !st.GitHub || st.RamaActual != "feat/ep-01-h3" || len(st.Epicas) != 1 || st.Epicas[0].Titulo != "Pagos" {
		t.Errorf("estado general mal: github=%t rama=%q epicas=%+v", st.GitHub, st.RamaActual, st.Epicas)
	}
	if st.Reporte.General["guard-bash"] != 1 {
		t.Errorf("los bloqueos de general.jsonl deben contar: %+v", st.Reporte.General)
	}
	if len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "registro de EP-01-H2 inválido") {
		t.Errorf("un registro roto es un aviso, no un error: %v", st.Avisos)
	}
	if !st.Actualizado.Equal(fixed) {
		t.Errorf("hora de actualización: %v", st.Actualizado)
	}
}

func TestBuildWithoutStories(t *testing.T) {
	st, err := Build(Options{Root: t.TempDir(), Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Historias) != 0 || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "/rune:feature") {
		t.Fatalf("sin stories.json, el panel invita a planear: %+v", st)
	}
	data, _ := json.Marshal(st)
	if !strings.Contains(string(data), `"historias":[]`) {
		t.Fatal("las listas vacías van como [], no null, para el frontend")
	}
}

func TestBuildGHFailureIsAWarning(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	gh := func(string, ...string) (string, error) { return "", errors.New("gh: no autenticado") }
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil), GH: gh})
	if err != nil {
		t.Fatal(err)
	}
	if st.GitHub || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "no autenticado") {
		t.Fatalf("un fallo de gh es un aviso: %+v", st.Avisos)
	}
}

func TestBuildRejectsBadStories(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), `{"historias":[{"id":"EP-01-H1","campo_inventado":1}]}`)
	if _, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)}); err == nil {
		t.Fatal("un stories.json inválido es un error")
	}
}

func testServer(t *testing.T) http.Handler {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	return Server{
		Build:    func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) },
		Interval: 20 * time.Millisecond,
		Files:    Web(),
		Run:      func(string) error { return nil },
	}.Handler()
}

func TestServerState(t *testing.T) {
	h := testServer(t)
	tests := []struct {
		name   string
		method string
		host   string
		path   string
		code   int
	}{
		{"estado", http.MethodGet, "127.0.0.1:7777", "/api/state", 200},
		{"localhost", http.MethodGet, "localhost:7777", "/api/state", 200},
		{"host externo", http.MethodGet, "evil.example:7777", "/api/state", 403},
		{"solo GET", http.MethodPost, "127.0.0.1:7777", "/api/state", 405},
		{"página", http.MethodGet, "127.0.0.1:7777", "/", 200},
		{"vendor", http.MethodGet, "127.0.0.1:7777", "/vendor/vue.global.prod.js", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.code {
				t.Fatalf("código %d, se esperaba %d: %s", rec.Code, tt.code, rec.Body.String())
			}
			if tt.code == 200 && !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") {
				t.Fatal("falta la política de seguridad de contenido")
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Host = "127.0.0.1:7777"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || len(st.Historias) != 4 {
		t.Fatalf("estado inválido: %v %s", err, rec.Body.String())
	}
}

func TestServerEvents(t *testing.T) {
	srv := httptest.NewServer(testServer(t))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	req.Host = "127.0.0.1"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var estados, sinCambios int
	for sc.Scan() && (estados < 1 || sinCambios < 2) {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "data: {"):
			// La actualización en vivo trae lo mismo que /api/state: sin
			// "ejecutar", el panel escondía los botones al primer evento.
			var st State
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &st); err != nil || !st.Ejecutar {
				t.Fatalf("el estado en vivo debe avisar que se puede ejecutar: %v %s", err, line)
			}
		case line == "event: estado":
			estados++
		case strings.HasPrefix(line, ": sin cambios"):
			sinCambios++
		}
	}
	if estados != 1 || sinCambios < 2 {
		t.Fatalf("se esperaba un estado y luego avisos sin cambios: estados=%d sin cambios=%d", estados, sinCambios)
	}
}

func TestWebFiles(t *testing.T) {
	for _, f := range []string{"index.html", "app.js", "markdown.js", "studio.css", "vendor/vue.global.prod.js", "vendor/quasar.umd.prod.js", "vendor/quasar.prod.css", "vendor/inter.woff2", "vendor/LICENSES.md"} {
		if _, err := fs.Stat(Web(), f); err != nil {
			t.Errorf("falta %s en el binario: %v", f, err)
		}
	}
	index, _ := fs.ReadFile(Web(), "index.html")
	if strings.Contains(string(index), `src="http`) || strings.Contains(string(index), `href="http`) {
		t.Error("el panel no carga nada de internet: todo sale del binario")
	}
	// markdown.js tiene que cargarse antes que app.js, que lo usa al arrancar.
	if md, app := strings.Index(string(index), `src="markdown.js"`), strings.Index(string(index), `src="app.js"`); md < 0 || md > app {
		t.Error("index.html carga markdown.js antes que app.js")
	}
	// El documento se escapa antes de darle formato: el renderizador no
	// puede usar innerHTML ni evaluar código.
	md, _ := fs.ReadFile(Web(), "markdown.js")
	for _, bad := range []string{"innerHTML", "eval(", "new Function"} {
		if strings.Contains(string(md), bad) {
			t.Errorf("markdown.js no debe usar %s", bad)
		}
	}
}

func TestBuildBranchEdgeCases(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	git := fakeGit("main", []string{"feat/ep-01-h1", "feat/ep-01-h2"}, map[string]string{
		"feat/ep-01-h1:.rune/stories.json": "{roto",
		"feat/ep-01-h2:.rune/stories.json": `{"historias":[{"id":"EP-09-H1","epica":"EP-09","titulo":"otra","criterios":["c"],"pasa":true,"intentos":1}]}`,
	})
	st, err := Build(Options{Root: root, Git: git})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "feat/ep-01-h1: stories.json inválido") {
		t.Fatalf("stories.json roto en una rama es un aviso: %v", st.Avisos)
	}
	for _, h := range st.Historias[:2] {
		if h.Stage != StageWorking || h.Pasa {
			t.Errorf("%s: sin datos válidos de la rama queda en curso con los datos de main: %+v", h.ID, h)
		}
	}
}

func TestLoadPRsInvalidJSON(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	gh := func(string, ...string) (string, error) { return "no es json", nil }
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil), GH: gh})
	if err != nil {
		t.Fatal(err)
	}
	if st.GitHub || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "respuesta de gh inválida") {
		t.Fatalf("respuesta de gh inválida es un aviso: %v", st.Avisos)
	}
}

func TestPRWithNeedsDecisionLabel(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	gh := func(string, ...string) (string, error) {
		return `[{"number":5,"url":"u","state":"OPEN","isDraft":false,"headRefName":"feat/ep-01-h1","labels":[{"name":"needs-decision"}]}]`, nil
	}
	st, err := Build(Options{Root: root, Git: fakeGit("main", []string{"feat/ep-01-h1"}, nil), GH: gh})
	if err != nil {
		t.Fatal(err)
	}
	if st.Historias[0].Stage != StageDecision {
		t.Fatalf("la etiqueta needs-decision lleva a necesita decisión: %+v", st.Historias[0])
	}
}

func TestServerBuildError(t *testing.T) {
	h := Server{Build: func() (State, error) { return State{}, errors.New("stories.json roto") }, Interval: 10 * time.Millisecond, Files: Web()}.Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "stories.json roto") {
		t.Fatalf("un error del estado es un 500 con el motivo: %d %s", rec.Code, rec.Body.String())
	}

	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if sc.Text() == "event: error" {
			return
		}
	}
	t.Fatal("el stream debe avisar el error con event: error")
}

func writeServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "prd.md"), "# PRD\nConciliar pagos.\n")
	runeDir := filepath.Join(root, ".rune")
	h := Server{
		Build:   func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) },
		Files:   Web(),
		RuneDir: runeDir,
		Token:   "secreto",
		Who:     func() string { return "Juan" },
	}.Handler()
	return h, runeDir
}

func TestServerWriteGuards(t *testing.T) {
	h, _ := writeServer(t)
	body := `{"etapa":"prd","nota":"ok"}`
	tests := []struct {
		name    string
		method  string
		ctype   string
		origin  string
		token   string
		body    string
		code    int
		wantErr string
	}{
		{"aprueba", "POST", "application/json", "http://127.0.0.1:7777", "secreto", body, 200, ""},
		{"sin token", "POST", "application/json", "http://127.0.0.1:7777", "", body, 403, "token"},
		{"token equivocado", "POST", "application/json", "http://127.0.0.1:7777", "otro", body, 403, "token"},
		{"origen de otro sitio", "POST", "application/json", "http://evil.example", "secreto", body, 403, "propio panel"},
		{"sin origen", "POST", "application/json", "", "secreto", body, 403, "propio panel"},
		{"formulario en vez de JSON", "POST", "application/x-www-form-urlencoded", "http://127.0.0.1:7777", "secreto", body, 415, "JSON"},
		{"GET", "GET", "application/json", "http://127.0.0.1:7777", "secreto", "", 405, "solo POST"},
		{"campo desconocido", "POST", "application/json", "http://127.0.0.1:7777", "secreto", `{"etapa":"prd","x":1}`, 400, "cuerpo inválido"},
		{"etapa desconocida", "POST", "application/json", "http://127.0.0.1:7777", "secreto", `{"etapa":"deploy"}`, 400, "etapa desconocida"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/approve", strings.NewReader(tt.body))
			req.Host = "127.0.0.1:7777"
			req.Header.Set("Content-Type", tt.ctype)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.token != "" {
				req.Header.Set("X-Rune-Token", tt.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.wantErr) {
				t.Fatalf("código %d (se esperaba %d): %s", rec.Code, tt.code, rec.Body.String())
			}
		})
	}
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:7777")
	req.Header.Set("X-Rune-Token", "secreto")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestServerApproveAndDecide(t *testing.T) {
	h, runeDir := writeServer(t)

	rec := post(h, "/api/approve", `{"etapa":"prd","nota":"fase 1"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "PRD aprobado por Juan") {
		t.Fatalf("aprobar: %d %s", rec.Code, rec.Body.String())
	}
	if _, st, _ := spec.ApprovalStatus(runeDir, "prd"); st != spec.ApprovalApproved {
		t.Fatal("la aprobación debe quedar en approvals.json")
	}

	rec = post(h, "/api/decide", `{"id":"EP-01-H1","decision":"replanear","motivo":""}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "motivo") {
		t.Fatalf("una decisión sin motivo se rechaza: %d %s", rec.Code, rec.Body.String())
	}
	rec = post(h, "/api/decide", `{"id":"EP-01-H1","decision":"replanear","motivo":"criterios ambiguos"}`)
	if rec.Code != 200 {
		t.Fatalf("decidir: %d %s", rec.Code, rec.Body.String())
	}
	if _, st, _ := spec.StoryStatus(filepath.Join(runeDir, "stories.json"), "EP-01-H1"); st != spec.StoryReplan {
		t.Fatal("la decisión debe quedar en stories.json")
	}
	log, err := os.ReadFile(filepath.Join(runeDir, "runs", "EP-01-H1.jsonl"))
	if err != nil || !strings.Contains(string(log), `"decision":"replanear"`) || !strings.Contains(string(log), `"por":"Juan"`) {
		t.Fatalf("la decisión debe quedar en el registro con quién la tomó: %s %v", log, err)
	}

	// El estado lleva el token para que el panel pueda actuar.
	req := httptest.NewRequest("GET", "/api/state", nil)
	req.Host = "127.0.0.1:7777"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"token":"secreto"`) {
		t.Fatal("el estado debe llevar el token de la sesión")
	}
}

func TestServerReadOnlyWithoutToken(t *testing.T) {
	h := testServer(t)
	rec := post(h, "/api/approve", `{"etapa":"prd"}`)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "solo lectura") {
		t.Fatalf("sin token el panel es de solo lectura: %d %s", rec.Code, rec.Body.String())
	}
}

func TestServerDoc(t *testing.T) {
	h, _ := writeServer(t)
	tests := []struct {
		query string
		code  int
		want  string
	}{
		{"etapa=prd", 200, "Conciliar pagos"},
		{"etapa=arquitectura", 404, "todavía no existe"},
		{"etapa=../../etc/passwd", 404, "documento desconocido"},
		{"", 404, "documento desconocido"},
	}
	for _, tt := range tests {
		req := httptest.NewRequest("GET", "/api/doc?"+tt.query, nil)
		req.Host = "127.0.0.1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%q: código %d, cuerpo %q", tt.query, rec.Code, rec.Body.String())
		}
	}
}

func TestPlanningInState(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "context.md"), "x")
	mustWrite(t, filepath.Join(root, ".rune", "prd.md"), "# PRD")
	mustWrite(t, filepath.Join(root, ".rune", "architecture.md"), "# Arq")
	if _, err := spec.Approve(filepath.Join(root, ".rune"), "prd", "Juan", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := spec.Approve(filepath.Join(root, ".rune"), "arquitectura", "Juan", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, ".rune", "architecture.md"), "# Arq cambiada")

	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range st.Planeacion {
		v := "listo"
		if !p.Listo {
			v = "pendiente"
		}
		if p.Aprobacion != nil {
			v += "/" + p.Aprobacion.Estado
		}
		got[p.ID] = v
	}
	want := map[string]string{"contexto": "listo", "dominio": "pendiente/falta", "prd": "listo/aprobada", "arquitectura": "listo/vencida", "epicas": "pendiente", "historias": "listo"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, se esperaba %q", k, got[k], v)
		}
	}
}

func TestPlanningSkills(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "project.yaml"), "skills_planificador: [crear-epicas]\nskills_analista: [recolectar]\n")
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range st.Planeacion {
		got[p.ID] = p.Etapa + ":" + strings.Join(p.Skills, ",")
	}
	want := map[string]string{"contexto": "analista:recolectar", "dominio": "analista:recolectar", "prd": "ba:", "epicas": "planificador:crear-epicas", "historias": "planificador:crear-epicas"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, se esperaba %q", k, got[k], v)
		}
	}

	mustWrite(t, filepath.Join(root, ".rune", "project.yaml"), "skills_ux: [a]\n")
	st, err = Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil || !strings.Contains(strings.Join(st.Avisos, " "), "etapa desconocida") {
		t.Fatalf("un project.yaml inválido queda como aviso: %v %v", st.Avisos, err)
	}
}

func TestPlanningSources(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	mustWrite(t, filepath.Join(runeDir, "stories.json"), storiesMain)
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil || st.Planeacion[0].ID != "contexto" {
		t.Fatalf("sin fuentes la planeación empieza en el contexto: %v %v", st.Planeacion, err)
	}

	mustWrite(t, filepath.Join(runeDir, "project.yaml"), "fuentes: [docs/]\n")
	st, _ = Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if p := st.Planeacion[0]; p.ID != "fuentes" || p.Listo || !p.Aprobable || p.Etapa != "analista" || p.Aprobacion.Estado != "falta" {
		t.Fatalf("con fuentes declaradas aparece el paso, pendiente: %+v", p)
	}

	mustWrite(t, filepath.Join(runeDir, "fuentes", "indice.json"), `{"documentos":[{"id":"doc-01","titulo":"API","origen":"docs/api.md","resumen":"doc-01.md"}]}`)
	mustWrite(t, filepath.Join(runeDir, "fuentes", "doc-01.md"), "La API cobra en pesos.\n")
	st, _ = Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if p := st.Planeacion[0]; p.ID != "fuentes" || !p.Listo {
		t.Fatalf("con corpus el paso está listo: %+v", p)
	}

	h := Server{Build: func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) }, Files: Web(), RuneDir: runeDir}.Handler()
	req := httptest.NewRequest("GET", "/api/doc?etapa=fuentes", nil)
	req.Host = "127.0.0.1:7777"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "## doc-01: API") || !strings.Contains(rec.Body.String(), "La API cobra en pesos.") {
		t.Fatalf("el panel muestra el corpus para revisarlo: %d %q", rec.Code, rec.Body.String())
	}

	mustWrite(t, filepath.Join(runeDir, "project.yaml"), "fuentes: docs/\n")
	st, _ = Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if !strings.Contains(strings.Join(st.Avisos, " "), "fuentes") {
		t.Fatalf("fuentes inválidas quedan como aviso: %v", st.Avisos)
	}
}

func TestPlanningProjectYAMLOnce(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "project.yaml"), "fuentes: [\n")
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range st.Avisos {
		if strings.HasPrefix(a, "project.yaml:") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("un project.yaml ilegible da un solo aviso: %v", st.Avisos)
	}
}

// gitRepo crea un repo real con una rama de historia.
func gitRepo(t *testing.T) (string, Runner) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no está instalado")
	}
	root := t.TempDir()
	git := func(dir string, args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return string(out), fmt.Errorf("git %v: %v: %s", args, err, out)
		}
		return string(out), nil
	}
	run := func(args ...string) {
		if out, err := git(root, args...); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Juan")
	run("config", "user.email", "juan@example.com")
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	run("add", "-A")
	run("commit", "-qm", "base")
	run("checkout", "-q", "-b", "feat/ep-01-h1")
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), strings.Replace(storiesMain, `"titulo":"Uno","criterios":["c"],"pasa":false,"intentos":0`, `"titulo":"Uno","criterios":["c"],"pasa":false,"intentos":3`, 1))
	run("commit", "-qam", "tres intentos")
	run("checkout", "-q", "main")
	return root, git
}

func TestDecideOnStoryBranch(t *testing.T) {
	root, git := gitRepo(t)
	o := Options{Root: root, Git: git}

	msg, err := DecideOnStoryBranch(o, "EP-01-H1", spec.DecisionOtroIntento, "faltaba un mock", "Juan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "commit en feat/ep-01-h1") {
		t.Fatalf("mensaje %q", msg)
	}
	out, _ := git(root, "show", "feat/ep-01-h1:.rune/stories.json")
	if !strings.Contains(out, `"extra": 1`) {
		t.Fatalf("la decisión debe quedar en la rama de la historia:\n%s", out)
	}
	logOut, _ := git(root, "log", "-1", "--format=%an %s", "feat/ep-01-h1")
	if !strings.Contains(logOut, "Juan chore: decisión sobre EP-01-H1 (otro-intento)") {
		t.Fatalf("commit de la persona: %q", logOut)
	}
	mainStories, _ := os.ReadFile(filepath.Join(root, ".rune", "stories.json"))
	if strings.Contains(string(mainStories), "extra") {
		t.Fatal("la copia de trabajo de main no cambia")
	}
	if wt, _ := git(root, "worktree", "list"); strings.Count(wt, "\n") != 1 {
		t.Fatalf("el worktree temporal debe borrarse:\n%s", wt)
	}

	// Sin rama, la decisión va a la copia de trabajo.
	msg, err = DecideOnStoryBranch(o, "EP-01-H2", spec.DecisionReplanear, "criterios ambiguos", "Juan")
	if err != nil || !strings.Contains(msg, "en tu copia") {
		t.Fatalf("sin rama: %q %v", msg, err)
	}
	if _, st, _ := spec.StoryStatus(filepath.Join(root, ".rune", "stories.json"), "EP-01-H2"); st != spec.StoryReplan {
		t.Fatal("la decisión sin rama queda en la copia de trabajo")
	}

	// Una decisión inválida no deja commit.
	before, _ := git(root, "rev-parse", "feat/ep-01-h1")
	if _, err := DecideOnStoryBranch(o, "EP-01-H1", spec.DecisionReactivar, "m", "Juan"); err == nil {
		t.Fatal("reactivar una historia en el flujo es un error")
	}
	after, _ := git(root, "rev-parse", "feat/ep-01-h1")
	if before != after {
		t.Fatal("una decisión rechazada no deja commit")
	}
	if _, err := DecideOnStoryBranch(o, "EP-09-H1", spec.DecisionReplanear, "m", "Juan"); err == nil {
		t.Fatal("historia inexistente")
	}
}

func TestNewToken(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if len(a) != 48 || a == b {
		t.Fatalf("token de 24 bytes en hex, distinto en cada sesión: %q %q", a, b)
	}
}

func TestServerApproveArchitectureWithoutWho(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "architecture.md"), "# Arq")
	h := Server{
		Build:   func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) },
		Files:   Web(),
		RuneDir: filepath.Join(root, ".rune"),
		Token:   "secreto",
	}.Handler()
	rec := post(h, "/api/approve", `{"etapa":"arquitectura"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Arquitectura aprobado por desconocido") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestBuildSkipsInvalidStoryID(t *testing.T) {
	root := t.TempDir()
	// El esquema de stories.json no revisa el formato del id; Build sí, antes
	// de usarlo en una ruta.
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), `{"historias":[{"id":"../../secreto","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":0}]}`)
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Historias) != 0 || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "inválido") {
		t.Fatalf("un id inválido se omite con un aviso: %+v", st)
	}
}

func TestDecideOnRemoteOnlyBranch(t *testing.T) {
	root, git := gitRepo(t)
	// Simula una rama que solo existe en origin: se renombra la local como
	// referencia remota.
	if _, err := git(root, "update-ref", "refs/remotes/origin/feat/ep-01-h1", "feat/ep-01-h1"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(root, "branch", "-D", "feat/ep-01-h1"); err != nil {
		t.Fatal(err)
	}
	msg, err := DecideOnStoryBranch(Options{Root: root, Git: git}, "EP-01-H1", spec.DecisionReplanear, "alcance nuevo", "Juan")
	if err != nil || !strings.Contains(msg, "commit en feat/ep-01-h1") {
		t.Fatalf("%q %v", msg, err)
	}
	if out, _ := git(root, "show", "feat/ep-01-h1:.rune/stories.json"); !strings.Contains(out, `"estado": "replanear"`) {
		t.Fatalf("se crea la rama local desde origin con la decisión:\n%s", out)
	}
}

func TestServerRestore(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	var got []string
	h := Server{
		Build:   func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) },
		Files:   Web(),
		RuneDir: filepath.Join(root, ".rune"),
		Token:   "secreto",
		Who:     func() string { return "Juan" },
		Restore: func(id, nombre, motivo, por string) (string, error) {
			got = []string{id, nombre, motivo, por}
			if nombre == "no-existe" {
				return "", errors.New("la historia EP-01-H1 no tiene el checkpoint")
			}
			return "EP-01-H1: guardado", nil
		},
	}.Handler()
	rec := post(h, "/api/restore", `{"id":"EP-01-H1","nombre":"pruebas","motivo":"mal camino"}`)
	if rec.Code != 200 || strings.Join(got, "|") != "EP-01-H1|pruebas|mal camino|Juan" {
		t.Fatalf("%d %s %v", rec.Code, rec.Body.String(), got)
	}
	rec = post(h, "/api/restore", `{"id":"EP-01-H1","nombre":"no-existe","motivo":"m"}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "no tiene el checkpoint") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}

	sinRestore, _ := writeServer(t)
	rec = post(sinRestore, "/api/restore", `{"id":"EP-01-H1","nombre":"pruebas","motivo":"m"}`)
	if rec.Code != 501 {
		t.Fatalf("sin Restore configurado, la acción no existe: %d", rec.Code)
	}
}

func TestRestoreOnStoryBranch(t *testing.T) {
	root, git := gitRepo(t)
	if _, err := git(root, "checkout", "-q", "feat/ep-01-h1"); err != nil {
		t.Fatal(err)
	}
	if _, err := human.Checkpoint(root, human.Git(git), "EP-01-H1", "pruebas"); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "extra.go"), "package x")
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "intento"}, {"checkout", "-q", "main"}} {
		if out, err := git(root, args...); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	msg, err := RestoreOnStoryBranch(Options{Root: root, Git: git}, "EP-01-H1", "pruebas", "mal camino", "Juan")
	if err != nil || !strings.Contains(msg, "commit en feat/ep-01-h1") {
		t.Fatalf("%q %v", msg, err)
	}
	if files, _ := git(root, "ls-tree", "-r", "--name-only", "feat/ep-01-h1"); strings.Contains(files, "extra.go") {
		t.Fatalf("la rama vuelve al checkpoint:\n%s", files)
	}
}

func TestServerRestoreBadBody(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	h := Server{
		Build: func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) }, Files: Web(),
		RuneDir: filepath.Join(root, ".rune"), Token: "secreto",
		Restore: func(string, string, string, string) (string, error) { return "", nil },
	}.Handler()
	if rec := post(h, "/api/restore", `{"id":"EP-01-H1","otro":1}`); rec.Code != 400 {
		t.Fatalf("cuerpo con campos desconocidos: %d", rec.Code)
	}
}

func TestServerSources(t *testing.T) {
	h, runeDir := writeServer(t)
	root := filepath.Dir(runeDir)
	mustWrite(t, filepath.Join(root, "docs", "api.md"), "# API")

	b64 := base64.StdEncoding.EncodeToString([]byte("%PDF-1.7"))
	rec := post(h, "/api/fuentes/subir", `{"nombre":"Contrato.pdf","contenido":"`+b64+`"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Contrato.pdf quedó en la bandeja") {
		t.Fatalf("subir: %d %s", rec.Code, rec.Body.String())
	}
	for name, tc := range map[string]struct{ body, want string }{
		"audio":           {`{"nombre":"r.mp3","contenido":"` + b64 + `"}`, "transcripción"},
		"base64 inválido": {`{"nombre":"a.pdf","contenido":"%%%"}`, "base64"},
		"campo extra":     {`{"nombre":"a.pdf","contenido":"","x":1}`, "cuerpo inválido"},
	} {
		if rec := post(h, "/api/fuentes/subir", tc.body); rec.Code != 400 || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}

	if rec := post(h, "/api/fuentes/ruta", `{"accion":"agregar","fuente":"docs/"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), "docs/ quedó en las fuentes") {
		t.Fatalf("agregar ruta: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(h, "/api/fuentes/ruta", `{"accion":"agregar","fuente":"no-existe/"}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "no existe") {
		t.Fatalf("ruta inexistente: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(h, "/api/fuentes/ruta", `{"accion":"borrar","fuente":"docs/"}`); rec.Code != 400 {
		t.Fatalf("acción desconocida: %d", rec.Code)
	}
	if rec := post(h, "/api/fuentes/ruta", `{"accion":"agregar","fuente":"docs/","x":1}`); rec.Code != 400 {
		t.Fatalf("campo extra: %d", rec.Code)
	}

	rec = post(h, "/api/fuentes/preparar", `{}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "2 archivo(s) listos para leer, 0 rechazado(s)") {
		t.Fatalf("preparar: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(h, "/api/fuentes/preparar", `{"x":1}`); rec.Code != 400 {
		t.Fatalf("preparar con campo extra: %d", rec.Code)
	}

	req := httptest.NewRequest("GET", "/api/state", nil)
	req.Host = "127.0.0.1:7777"
	got := httptest.NewRecorder()
	h.ServeHTTP(got, req)
	var st State
	if err := json.Unmarshal(got.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Fuentes == nil || strings.Join(st.Fuentes.Declaradas, ",") != "docs/" || strings.Join(st.Fuentes.Bandeja, ",") != "Contrato.pdf" || st.Fuentes.Preparado == nil || len(st.Fuentes.Preparado.Archivos) != 2 {
		t.Fatalf("estado de las fuentes: %+v", st.Fuentes)
	}
	if st.Planeacion[0].ID != "fuentes" {
		t.Fatal("con fuentes aparece el paso de recolección")
	}

	if rec := post(h, "/api/fuentes/ruta", `{"accion":"quitar","fuente":"docs/"}`); rec.Code != 200 {
		t.Fatalf("quitar ruta: %d %s", rec.Code, rec.Body.String())
	}
	mustWrite(t, filepath.Join(runeDir, "project.yaml"), "fuentes:\n  - \"no-existe/\"\n")
	if rec := post(h, "/api/fuentes/preparar", `{}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), "1 sin confirmar") {
		t.Fatalf("una ruta escrita a mano queda sin confirmar: %d %s", rec.Code, rec.Body.String())
	}
	mustWrite(t, filepath.Join(runeDir, "fuentes-declaradas.json"), `{"fuentes":["no-existe/"]}`)
	if rec := post(h, "/api/fuentes/preparar", `{}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "no existe") {
		t.Fatalf("preparar con una fuente que no existe: %d %s", rec.Code, rec.Body.String())
	}
	mustWrite(t, filepath.Join(runeDir, "entrada", "preparado.json"), "{roto")
	got = httptest.NewRecorder()
	h.ServeHTTP(got, req)
	if !strings.Contains(got.Body.String(), "preparado.json inválido") {
		t.Fatal("un preparado.json roto queda como aviso")
	}

	// Sin token, nada se escribe.
	ro := Server{Build: func() (State, error) { return State{}, nil }, Files: Web(), RuneDir: runeDir}.Handler()
	if rec := post(ro, "/api/fuentes/subir", `{"nombre":"a.pdf","contenido":"`+b64+`"}`); rec.Code != 403 {
		t.Fatalf("panel de solo lectura: %d", rec.Code)
	}
}

func TestAppManifest(t *testing.T) {
	h := Server{Build: func() (State, error) { return State{}, nil }, Files: Web()}.Handler()
	for path, want := range map[string]string{"/manifest.json": `"display": "standalone"`, "/icon.svg": "<svg", "/icon-192.png": "\x89PNG", "/": `rel="manifest"`} {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "127.0.0.1:7777"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	var m struct {
		Name  string `json:"name"`
		Icons []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	data, err := fs.ReadFile(Web(), "manifest.json")
	if err != nil || json.Unmarshal(data, &m) != nil || m.Name != "Runeforge Studio" || len(m.Icons) != 3 {
		t.Fatalf("manifiesto: %+v %v", m, err)
	}
	for _, ic := range m.Icons {
		if _, err := fs.Stat(Web(), ic.Src); err != nil {
			t.Errorf("falta el ícono %s", ic.Src)
		}
	}
}

// TestMarkdownRenderer corre los casos de testdata/markdown_test.js con node
// sobre el markdown.js embebido. Sin node se omite; en el CI siempre está.
func TestMarkdownRenderer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("el CI necesita node para probar markdown.js")
		}
		t.Skip("sin node")
	}
	src, err := fs.ReadFile(Web(), "markdown.js")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "markdown.js")
	if err := os.WriteFile(file, src, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join("testdata", "markdown_test.js"), file).CombinedOutput()
	if err != nil {
		t.Fatalf("markdown.js: %v\n%s", err, out)
	}
}

// quasarVisibility son las clases que Quasar reserva para mostrar u ocultar
// según el ancho de pantalla. Con class="md" el documento a aprobar
// desaparecía en pantallas grandes.
var quasarVisibility = map[string]bool{}

func init() {
	for _, c := range strings.Fields("xs sm md lg xl lt-sm lt-md lt-lg lt-xl gt-xs gt-sm gt-md gt-lg") {
		quasarVisibility[c] = true
	}
}

var (
	staticClass  = regexp.MustCompile(`(?:^|[^:\w-])class="([^"]*)"`)
	dynamicClass = regexp.MustCompile(`:class="([^"]*)"`)
	quoted       = regexp.MustCompile(`'([^']*)'`)
	// Un selector de CSS con una clase reservada, también al final de línea.
	reservedSelector = regexp.MustCompile(`(?m)\.(xs|sm|md|lg|xl|(?:lt|gt)-(?:xs|sm|md|lg|xl))(?:[\s,:{>.\[+~)]|$)`)
	objectKey        = regexp.MustCompile(`(?:[{,]\s*)(?:'([^']+)'|([\w-]+))\s*:`)
)

// reservedClasses devuelve las clases reservadas por Quasar que usa el HTML
// de una plantilla, en class="..." y en :class="...". De :class revisa los
// textos entre comillas y las claves de los objetos; el valor de una
// variable no se conoce sin correr la vista.
func reservedClasses(html string) []string {
	var found []string
	seen := map[string]bool{}
	check := func(list string) {
		for _, c := range strings.Fields(list) {
			if quasarVisibility[c] && !seen[c] {
				seen[c] = true
				found = append(found, c)
			}
		}
	}
	for _, m := range staticClass.FindAllStringSubmatch(html, -1) {
		check(m[1])
	}
	for _, m := range dynamicClass.FindAllStringSubmatch(html, -1) {
		for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
			check(q[1])
		}
		for _, k := range objectKey.FindAllStringSubmatch(m[1], -1) {
			check(k[1] + " " + k[2])
		}
	}
	return found
}

func TestReservedSelector(t *testing.T) {
	for css, want := range map[string]bool{
		".doc-md p { }":           false,
		".md-code { }":            false,
		".md { }":                 true,
		"a.md,\n.x { }":           true,
		".card .md\n{ }":          true,
		".gt-sm:hover { }":        true,
		"@media (min-width: 1px)": false,
	} {
		if got := reservedSelector.MatchString(css); got != want {
			t.Errorf("%q: %v, se esperaba %v", css, got, want)
		}
	}
}

func TestReservedClasses(t *testing.T) {
	for html, want := range map[string]string{
		`<a class="doc-md md-code">`:               "",
		`<a class="btn md">`:                       "md",
		`<a :class="{ md: open, done: x }">`:       "md",
		`<a :class="{ 'gt-sm': wide }">`:           "gt-sm",
		`<a :class="'s-' + stage">`:                "",
		`<a :class="open ? 'xl' : 'card'">`:        "xl",
		`<a class="card" :class="{ primary: x }">`: "",
	} {
		if got := strings.Join(reservedClasses(html), ","); got != want {
			t.Errorf("%s: %q, se esperaba %q", html, got, want)
		}
	}
}

// TestNoQuasarVisibilityClasses evita usar como clase propia los nombres que
// Quasar reserva para la visibilidad por pantalla.
func TestNoQuasarVisibilityClasses(t *testing.T) {
	// Las plantillas van en app.js y en cualquier .html del panel.
	pages, err := fs.Glob(Web(), "*.html")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no encontré las páginas del panel: %v", err)
	}
	for _, name := range append([]string{"app.js"}, pages...) {
		data, err := fs.ReadFile(Web(), name)
		if err != nil {
			t.Fatal(err)
		}
		if found := reservedClasses(string(data)); len(found) > 0 {
			t.Errorf("%s usa %v, que Quasar reserva para la visibilidad por pantalla", name, found)
		}
	}
	css, err := fs.ReadFile(Web(), "studio.css")
	if err != nil {
		t.Fatal(err)
	}
	if m := reservedSelector.FindString(string(css)); m != "" {
		t.Errorf("studio.css define %q, que Quasar reserva para la visibilidad por pantalla", m)
	}
}

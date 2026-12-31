// Package studio arma el estado del panel de Runeforge Studio (rune ui) a
// partir del repo: historias, épicas, ramas de cada historia, su registro y,
// si hay gh, sus PRs.
//
// Solo lee. El estado de una corrida en GitHub se ve con git fetch y git show
// sobre la rama de la historia, sin hacer checkout.
package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jcasmer/runeforge/internal/fuentes"
	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

// Stage es la etapa de una historia en el tablero.
type Stage string

// Etapas, en el orden del tablero.
const (
	StagePending  Stage = "pendiente"
	StageWorking  Stage = "en_curso"
	StageReview   Stage = "en_revision"
	StageDecision Stage = "decision"
	StageDone     Stage = "lista"
)

// Stages es el orden de las columnas del tablero.
var Stages = []Stage{StagePending, StageWorking, StageReview, StageDecision, StageDone}

// Runner ejecuta un comando en dir y devuelve su salida estándar. Se inyecta
// para probar sin git ni gh reales.
type Runner func(dir string, args ...string) (string, error)

// PR es lo que el panel muestra del PR de una historia.
type PR struct {
	Number   int      `json:"number"`
	URL      string   `json:"url"`
	State    string   `json:"state"` // OPEN, MERGED o CLOSED
	IsDraft  bool     `json:"isDraft"`
	Labels   []string `json:"labels"`
	HeadRef  string   `json:"-"`
	Decision bool     `json:"-"`
}

// StoryView es una historia con todo lo que el panel muestra de ella.
type StoryView struct {
	ID         string             `json:"id"`
	Epica      string             `json:"epica"`
	Titulo     string             `json:"titulo"`
	Criterios  []string           `json:"criterios"`
	Feature    string             `json:"feature,omitempty"` // incremento de su épica; vacío: la base
	PlanListo  bool               `json:"plan_listo"`        // el plan de su incremento está aprobado
	PlanFalta  string             `json:"plan_falta,omitempty"`
	Pasa       bool               `json:"pasa"`
	Intentos   int                `json:"intentos"`
	Tope       int                `json:"tope"`
	Estado     string             `json:"estado,omitempty"`
	Decisiones []string           `json:"decisiones"`
	Stage      Stage              `json:"etapa"`
	Branch     string             `json:"rama,omitempty"`
	PR         *PR                `json:"pr,omitempty"`
	Eventos    []runlog.Event     `json:"eventos"`
	Resumen    runlog.StoryReport `json:"resumen"`
}

// PlanStep es un paso de la planeación de /rune:feature.
type PlanStep struct {
	ID         string        `json:"id"`
	Titulo     string        `json:"titulo"`
	Archivo    string        `json:"archivo"`
	Listo      bool          `json:"listo"`
	Aprobable  bool          `json:"aprobable"`
	Aprobacion *ApprovalView `json:"aprobacion,omitempty"`
	Etapa      string        `json:"etapa"`            // rol que hace el paso
	Skills     []string      `json:"skills,omitempty"` // skills de project.yaml para esa etapa
}

// ApprovalView es el estado de la aprobación de una etapa.
type ApprovalView struct {
	Estado string    `json:"estado"` // aprobada, vencida o falta
	Por    string    `json:"por,omitempty"`
	Fecha  time.Time `json:"fecha,omitempty"`
	Nota   string    `json:"nota,omitempty"`
}

// EpicView es una épica para el tablero.
type EpicView struct {
	ID      string `json:"id"`
	Titulo  string `json:"titulo"`
	Feature string `json:"feature,omitempty"`
}

// FeatureView es un incremento de .rune/features con los pasos de su
// planeación.
type FeatureView struct {
	ID         string     `json:"id"`
	Planeacion []PlanStep `json:"planeacion"`
}

// State es todo lo que el panel necesita.
type State struct {
	Proyecto    string        `json:"proyecto"`
	RamaActual  string        `json:"rama_actual,omitempty"`
	Planeacion  []PlanStep    `json:"planeacion"`
	Incrementos []FeatureView `json:"incrementos"`
	Fuentes     *SourcesView  `json:"fuentes"`
	Epicas      []EpicView    `json:"epicas"`
	Historias   []StoryView   `json:"historias"`
	Etapas      []Stage       `json:"etapas"`
	Reporte     runlog.Report `json:"reporte"`
	GitHub      bool          `json:"github"`
	Avisos      []string      `json:"avisos"`
	Actualizado time.Time     `json:"actualizado"`
	Token       string        `json:"token,omitempty"` // lo pone el servidor para las acciones
	Ejecutar    bool          `json:"ejecutar"`        // el panel puede abrir Claude Code en una terminal
}

// Options configura Build.
type Options struct {
	Root string // raíz del proyecto (donde está .rune)
	Git  Runner // obligatorio
	GH   Runner // opcional: sin gh no hay PRs
	Now  func() time.Time
}

// Build arma el estado del proyecto. Un problema con una historia se reporta
// como aviso; solo falla si no puede leer .rune/stories.json.
func Build(o Options) (State, error) {
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	st := State{
		Proyecto:    filepath.Base(absOr(o.Root)),
		Etapas:      Stages,
		Epicas:      []EpicView{},
		Incrementos: []FeatureView{},
		Historias:   []StoryView{},
		Avisos:      []string{},
		Actualizado: now().UTC(),
	}
	runeDir := filepath.Join(o.Root, ".rune")
	st.Planeacion = planning(runeDir, &st.Avisos)
	st.Fuentes = sourcesView(runeDir, &st.Avisos)

	data, err := os.ReadFile(filepath.Join(runeDir, "stories.json"))
	if errors.Is(err, os.ErrNotExist) {
		st.Avisos = append(st.Avisos, "No hay .rune/stories.json todavía: corre /rune:feature para planear.")
		st.Incrementos = featuresPlanning(runeDir, loadEpics(runeDir, &st.Avisos), nil, &st.Avisos)
		st.Reporte = runlog.Summarize(nil)
		return st, nil
	}
	if err != nil {
		return st, err
	}
	stories, err := spec.ParseStories(data)
	if err != nil {
		return st, fmt.Errorf(".rune/stories.json: %w", err)
	}

	st.Epicas = loadEpics(runeDir, &st.Avisos)
	epicFeature := map[string]string{}
	for _, e := range st.Epicas {
		epicFeature[e.ID] = e.Feature
	}
	// El plan de cada incremento se revisa una vez, no por historia.
	planOf := map[string]error{}
	planReady := func(feature string) error {
		if err, ok := planOf[feature]; ok {
			return err
		}
		err := spec.PlanReady(runeDir, feature)
		planOf[feature] = err
		return err
	}
	if out, err := o.Git(o.Root, "symbolic-ref", "--short", "HEAD"); err == nil {
		st.RamaActual = strings.TrimSpace(out)
	}
	branches := storyBranches(o)
	prs := map[string]*PR{}
	if o.GH != nil {
		var err error
		if prs, err = loadPRs(o); err != nil {
			st.Avisos = append(st.Avisos, "No se pudieron leer los PRs con gh: "+err.Error())
		} else {
			st.GitHub = true
		}
	}

	var all []runlog.Event
	for _, s := range stories {
		if !spec.ValidStoryID(s.ID) {
			st.Avisos = append(st.Avisos, fmt.Sprintf("stories.json: id %q inválido; la historia se omite", s.ID))
			continue
		}
		v := StoryView{ID: s.ID, Epica: s.Epica, Titulo: s.Titulo, Criterios: s.Criterios, Eventos: []runlog.Event{}, Feature: epicFeature[s.Epica]}
		if err := planReady(v.Feature); err != nil {
			v.PlanFalta = err.Error()
		} else {
			v.PlanListo = true
		}
		branch := "feat/" + strings.ToLower(s.ID)
		ref, hasBranch := branches[branch]
		if hasBranch {
			v.Branch = ref
			if fresh, ok := storyFromBranch(o, runeDir, ref, branch == st.RamaActual, s.ID, &st.Avisos); ok {
				s = fresh
			}
			v.Eventos = eventsFromBranch(o, runeDir, ref, branch == st.RamaActual, s.ID, &st.Avisos)
		}
		v.Pasa, v.Intentos, v.Tope, v.Estado = s.Pasa, s.Intentos, s.Tope(), s.Estado
		v.Decisiones = decisionsFor(s)
		v.PR = prs[branch]
		v.Stage = stageOf(s, hasBranch, v.PR)
		all = append(all, v.Eventos...)
		st.Historias = append(st.Historias, v)
	}

	// Los eventos fuera de una historia (general.jsonl) del árbol de trabajo.
	if general, err := os.ReadFile(filepath.Join(runeDir, runlog.Dir, runlog.General+".jsonl")); err == nil {
		if events, err := runlog.Parse(general); err == nil {
			all = append(all, events...)
		} else {
			st.Avisos = append(st.Avisos, "general.jsonl: "+err.Error())
		}
	}

	st.Incrementos = featuresPlanning(runeDir, st.Epicas, st.Historias, &st.Avisos)
	st.Reporte = runlog.Summarize(all)
	byID := map[string]runlog.StoryReport{}
	for _, r := range st.Reporte.Historias {
		byID[r.Historia] = r
	}
	for i := range st.Historias {
		if r, ok := byID[st.Historias[i].ID]; ok {
			st.Historias[i].Resumen = r
		} else {
			st.Historias[i].Resumen = runlog.StoryReport{Historia: st.Historias[i].ID, Bloqueos: map[string]int{}}
		}
	}
	return st, nil
}

// stageOf decide la columna de una historia. El orden importa: una historia
// que pasó está lista aunque tenga un PR abierto. Una descartada se cierra
// con las listas; una para replanear espera una decisión.
func stageOf(s spec.Story, hasBranch bool, pr *PR) Stage {
	switch {
	case s.Pasa || (pr != nil && pr.State == "MERGED") || s.Estado == spec.EstadoDescartada:
		return StageDone
	case s.Estado == spec.EstadoReplanear || s.Intentos >= s.Tope() || (pr != nil && pr.Decision):
		return StageDecision
	case pr != nil && pr.State == "OPEN":
		return StageReview
	case hasBranch || s.Intentos > 0:
		return StageWorking
	default:
		return StagePending
	}
}

// decisionsFor dice qué decisiones admite la historia, con las mismas reglas
// que spec.DecideStory, para que el panel solo ofrezca lo que se puede hacer.
func decisionsFor(s spec.Story) []string {
	switch {
	case s.Pasa:
		return []string{}
	case s.Estado == spec.EstadoReplanear:
		return []string{spec.DecisionReactivar, spec.DecisionDescartar}
	case s.Estado == spec.EstadoDescartada:
		return []string{spec.DecisionReactivar}
	case s.Intentos >= s.Tope():
		d := []string{}
		if s.Extra < spec.MaxExtra {
			d = append(d, spec.DecisionOtroIntento)
		}
		return append(d, spec.DecisionReplanear, spec.DecisionDescartar)
	default:
		return []string{spec.DecisionReplanear, spec.DecisionDescartar}
	}
}

// planning arma los pasos de /rune:feature y el estado de sus aprobaciones.
func planning(runeDir string, avisos *[]string) []PlanStep {
	exists := func(rel string) bool {
		info, err := os.Stat(filepath.Join(runeDir, rel))
		return err == nil && (info.IsDir() || info.Size() > 0)
	}
	epics, _ := filepath.Glob(filepath.Join(runeDir, "epics", "*.md"))
	steps := []PlanStep{
		{ID: "contexto", Titulo: "Contexto", Archivo: "context.md", Listo: exists("context.md"), Etapa: "analista"},
		{ID: "dominio", Titulo: "Dominio", Archivo: spec.DomainFile, Listo: exists(spec.DomainFile), Aprobable: true, Etapa: "analista"},
		{ID: "prd", Titulo: "PRD", Archivo: "prd.md", Listo: exists("prd.md"), Aprobable: true, Etapa: "ba"},
		{ID: "arquitectura", Titulo: "Arquitectura", Archivo: "architecture.md", Listo: exists("architecture.md"), Aprobable: true, Etapa: "arquitecto"},
		{ID: "epicas", Titulo: "Épicas", Archivo: "epics/", Listo: len(epics) > 0, Etapa: "planificador"},
		{ID: "historias", Titulo: "Historias", Archivo: "stories.json", Listo: exists("stories.json"), Etapa: "planificador"},
	}
	// La recolección es opcional: aparece si ya hay corpus o si project.yaml
	// declara fuentes.
	// project.yaml se lee una vez: si no se puede interpretar, sale un solo
	// aviso y no uno por cada cosa que se lee de él.
	declared := false
	var stages map[string][]string
	if data, err := os.ReadFile(filepath.Join(runeDir, "project.yaml")); err == nil {
		if _, err := spec.ParseFlatYAML(data); err != nil {
			*avisos = append(*avisos, "project.yaml: "+err.Error())
		} else {
			srcs, err := spec.ProjectSources(data)
			if err != nil {
				*avisos = append(*avisos, "project.yaml: "+err.Error())
			}
			declared = len(srcs) > 0
			var errs []error
			stages, errs = spec.StageSkills(data)
			for _, e := range errs {
				*avisos = append(*avisos, "project.yaml: "+e.Error())
			}
		}
	}
	if inbox, _ := fuentes.InboxFiles(runeDir); len(inbox) > 0 {
		declared = true
	}
	if declared || exists(spec.SourcesDir) {
		steps = append([]PlanStep{{ID: "fuentes", Titulo: "Fuentes", Archivo: spec.SourcesDir + "/", Listo: exists(filepath.Join(spec.SourcesDir, spec.SourcesIndex)), Aprobable: true, Etapa: "analista"}}, steps...)
	}
	// Las skills que project.yaml asigna a cada etapa de la planeación.
	for i := range steps {
		steps[i].Skills = stages[steps[i].Etapa]
	}
	addApprovals(runeDir, steps, avisos)
	return steps
}

// addApprovals completa el estado de la aprobación de los pasos aprobables.
func addApprovals(runeDir string, steps []PlanStep, avisos *[]string) {
	for i := range steps {
		if !steps[i].Aprobable {
			continue
		}
		a, state, err := spec.ApprovalStatus(runeDir, steps[i].ID)
		if err != nil {
			*avisos = append(*avisos, err.Error())
			continue
		}
		view := &ApprovalView{Estado: "falta"}
		switch state {
		case spec.ApprovalApproved:
			view = &ApprovalView{Estado: "aprobada", Por: a.Por, Fecha: a.Fecha, Nota: a.Nota}
		case spec.ApprovalStale:
			view = &ApprovalView{Estado: "vencida", Por: a.Por, Fecha: a.Fecha, Nota: a.Nota}
		}
		steps[i].Aprobacion = view
	}
}

// featuresPlanning arma la planeación de cada incremento de .rune/features:
// su contexto, el dominio (que es del proyecto), su PRD, sus cambios de
// arquitectura si los tiene, y sus épicas e historias.
func featuresPlanning(runeDir string, epics []EpicView, stories []StoryView, avisos *[]string) []FeatureView {
	features, err := spec.Features(runeDir)
	if err != nil {
		*avisos = append(*avisos, err.Error())
	}
	out := []FeatureView{}
	for _, f := range features {
		dir := spec.FeaturesDir + "/" + f + "/"
		exists := func(rel string) bool {
			info, err := os.Stat(filepath.Join(runeDir, rel))
			return err == nil && info.Size() > 0
		}
		hasEpics, hasStories := false, false
		inFeature := map[string]bool{}
		for _, e := range epics {
			if e.Feature == f {
				hasEpics = true
				inFeature[e.ID] = true
			}
		}
		for _, s := range stories {
			if inFeature[s.Epica] {
				hasStories = true
			}
		}
		arch := dir + "architecture.md"
		steps := []PlanStep{
			{ID: "contexto/" + f, Titulo: "Contexto", Archivo: dir + "context.md", Listo: exists(dir + "context.md"), Etapa: "analista"},
			{ID: "dominio", Titulo: "Dominio", Archivo: spec.DomainFile, Listo: exists(spec.DomainFile), Aprobable: true, Etapa: "analista"},
			{ID: spec.StageID("prd", f), Titulo: "PRD", Archivo: dir + "prd.md", Listo: exists(dir + "prd.md"), Aprobable: true, Etapa: "ba"},
			// Sin cambios de arquitectura, el incremento usa la base y no
			// hay nada que aprobar.
			{ID: spec.StageID("arquitectura", f), Titulo: "Cambios de arquitectura", Archivo: arch, Listo: exists(arch), Aprobable: exists(arch), Etapa: "arquitecto"},
			{ID: "epicas/" + f, Titulo: "Épicas", Archivo: "epics/", Listo: hasEpics, Etapa: "planificador"},
			{ID: "historias/" + f, Titulo: "Historias", Archivo: "stories.json", Listo: hasStories, Etapa: "planificador"},
		}
		addApprovals(runeDir, steps, avisos)
		out = append(out, FeatureView{ID: f, Planeacion: steps})
	}
	return out
}

// storyBranches devuelve las ramas feat/... por nombre corto. Si existe la
// rama local y la de origin, usa la local: es donde trabaja la persona.
func storyBranches(o Options) map[string]string {
	out, err := o.Git(o.Root, "for-each-ref", "--format=%(refname:short)", "refs/heads/feat/", "refs/remotes/origin/feat/")
	if err != nil {
		return map[string]string{}
	}
	refs := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		ref := strings.TrimSpace(line)
		if ref == "" {
			continue
		}
		name := strings.TrimPrefix(ref, "origin/")
		if _, ok := refs[name]; ok && strings.HasPrefix(ref, "origin/") {
			continue
		}
		refs[name] = ref
	}
	return refs
}

// readRef lee un archivo de la rama: del árbol de trabajo si es la rama
// actual (así se ve lo que aún no tiene commit), o con git show si no.
func readRef(o Options, runeDir, ref string, current bool, rel string) ([]byte, error) {
	if current {
		return os.ReadFile(filepath.Join(runeDir, filepath.FromSlash(rel)))
	}
	out, err := o.Git(o.Root, "show", ref+":.rune/"+rel)
	if err != nil {
		return nil, os.ErrNotExist
	}
	return []byte(out), nil
}

func storyFromBranch(o Options, runeDir, ref string, current bool, id string, avisos *[]string) (spec.Story, bool) {
	data, err := readRef(o, runeDir, ref, current, "stories.json")
	if err != nil {
		return spec.Story{}, false
	}
	stories, err := spec.ParseStories(data)
	if err != nil {
		*avisos = append(*avisos, fmt.Sprintf("%s: stories.json inválido: %v", ref, err))
		return spec.Story{}, false
	}
	for _, s := range stories {
		if s.ID == id {
			return s, true
		}
	}
	return spec.Story{}, false
}

func eventsFromBranch(o Options, runeDir, ref string, current bool, id string, avisos *[]string) []runlog.Event {
	data, err := readRef(o, runeDir, ref, current, runlog.Dir+"/"+id+".jsonl")
	if err != nil {
		return []runlog.Event{}
	}
	events, err := runlog.Parse(data)
	if err != nil {
		*avisos = append(*avisos, fmt.Sprintf("%s: registro de %s inválido: %v", ref, id, err))
		return []runlog.Event{}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Fecha.Before(events[j].Fecha) })
	return events
}

func loadEpics(runeDir string, avisos *[]string) []EpicView {
	paths, _ := filepath.Glob(filepath.Join(runeDir, "epics", "*.md"))
	sort.Strings(paths)
	epics := []EpicView{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		e, err := spec.ParseEpic(data)
		if err != nil {
			*avisos = append(*avisos, filepath.Base(p)+": "+err.Error())
			continue
		}
		epics = append(epics, EpicView{ID: e.ID, Titulo: e.Titulo, Feature: e.Feature})
	}
	return epics
}

// loadPRs lee los PRs de las ramas de historia con gh.
func loadPRs(o Options) (map[string]*PR, error) {
	out, err := o.GH(o.Root, "pr", "list", "--state", "all", "--limit", "200", "--json", "number,url,state,isDraft,headRefName,labels")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Number      int    `json:"number"`
		URL         string `json:"url"`
		State       string `json:"state"`
		IsDraft     bool   `json:"isDraft"`
		HeadRefName string `json:"headRefName"`
		Labels      []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("respuesta de gh inválida: %w", err)
	}
	prs := map[string]*PR{}
	// gh lista primero los más recientes: se queda con el último PR de cada
	// rama.
	for _, r := range raw {
		if _, ok := prs[r.HeadRefName]; ok || !strings.HasPrefix(r.HeadRefName, "feat/") {
			continue
		}
		pr := &PR{Number: r.Number, URL: r.URL, State: r.State, IsDraft: r.IsDraft, HeadRef: r.HeadRefName, Labels: []string{}}
		for _, l := range r.Labels {
			pr.Labels = append(pr.Labels, l.Name)
			if l.Name == "needs-decision" {
				pr.Decision = true
			}
		}
		prs[r.HeadRefName] = pr
	}
	return prs, nil
}

func absOr(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

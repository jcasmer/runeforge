package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// FeaturesDir guarda un requerimiento nuevo sobre un proyecto que ya tiene
// planeación: .rune/features/<nombre>/ con su contexto, su PRD y, si cambia
// la arquitectura, un architecture.md con solo los cambios. El primer
// requerimiento queda en la raíz de .rune/ como la base; el dominio y la
// arquitectura base son de todo el proyecto.
const FeaturesDir = "features"

// featureStages son las etapas que se aprueban por incremento.
var featureStages = map[string]bool{"prd": true, "arquitectura": true}

var featureName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)

// ValidFeature dice si nombre sirve como nombre de incremento: minúsculas,
// números y guiones, de 2 a 40 caracteres.
func ValidFeature(nombre string) bool { return featureName.MatchString(nombre) }

// StageID arma el id de una etapa: "prd" para la base y "prd/reembolsos"
// para el incremento reembolsos.
func StageID(etapa, feature string) string {
	if feature == "" {
		return etapa
	}
	return etapa + "/" + feature
}

// StageFile devuelve el documento que se aprueba en una etapa, relativo a
// .rune. Acepta las etapas de la base (prd) y las de un incremento
// (prd/reembolsos).
func StageFile(etapa string) (string, bool) {
	if file, ok := Stages[etapa]; ok {
		return file, true
	}
	stage, feature, ok := strings.Cut(etapa, "/")
	if !ok || !featureStages[stage] || !ValidFeature(feature) {
		return "", false
	}
	return FeaturesDir + "/" + feature + "/" + Stages[stage], true
}

// Features lista los incrementos de .rune/features, en orden alfabético.
func Features(runeDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(runeDir, FeaturesDir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && ValidFeature(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// checkFeatures revisa las carpetas de los incrementos: nombres válidos y un
// PRD en cada una, y que las épicas apunten a incrementos que existen.
func checkFeatures(dir string, epicFeature map[string]string) []error {
	var errs []error
	entries, err := os.ReadDir(filepath.Join(dir, FeaturesDir))
	if err != nil && !os.IsNotExist(err) {
		return []error{err}
	}
	exists := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		switch {
		case !e.IsDir():
			errs = append(errs, fmt.Errorf("%s/%s: en %s/ solo van carpetas, una por incremento", FeaturesDir, name, FeaturesDir))
			continue
		case !ValidFeature(name):
			errs = append(errs, fmt.Errorf("%s/%s: el nombre de un incremento va en minúsculas, con números y guiones (2 a 40 caracteres)", FeaturesDir, name))
			continue
		}
		exists[name] = true
		if info, err := os.Stat(filepath.Join(dir, FeaturesDir, name, "prd.md")); err != nil || info.Size() == 0 {
			errs = append(errs, fmt.Errorf("%s/%s: falta el prd.md del incremento", FeaturesDir, name))
		}
	}
	ids := make([]string, 0, len(epicFeature))
	for id := range epicFeature {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if f := epicFeature[id]; f != "" && !exists[f] {
			errs = append(errs, fmt.Errorf("%s: el incremento %q no existe en %s/", id, f, FeaturesDir))
		}
	}
	return errs
}

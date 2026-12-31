package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const domainOK = `# Dominio: conciliación de pagos

## Glosario

- **Extracto**: archivo CSV que entrega el banco.

## Reglas de negocio

### RN-01: Un pago se concilia una sola vez

Un pago no puede quedar asociado a dos líneas del extracto.

- Fuente: corpus/reglas-conciliacion.md, sección 2
- Ejemplo: el pago P-10 ya conciliado con la línea 4 no se ofrece para la línea 9.

### RN-02: Montos con dos decimales

Los montos se comparan con exactamente dos decimales.

- **Fuente:** requerimiento

## Preguntas abiertas

- P-01: ¿Qué pasa con los pagos en otra moneda?
`

func TestParseDomain(t *testing.T) {
	d, errs := ParseDomain([]byte(domainOK))
	if len(errs) != 0 {
		t.Fatalf("errores: %v", errs)
	}
	if len(d.Reglas) != 2 {
		t.Fatalf("reglas: %+v", d.Reglas)
	}
	r := d.Reglas[0]
	if r.ID != "RN-01" || r.Titulo != "Un pago se concilia una sola vez" || r.Fuente != "corpus/reglas-conciliacion.md, sección 2" || !strings.Contains(r.Texto, "dos líneas") || strings.Contains(r.Texto, "Fuente") {
		t.Fatalf("regla 1: %+v", r)
	}
	if d.Reglas[1].Fuente != "requerimiento" {
		t.Fatalf("la fuente puede ir en negrita: %+v", d.Reglas[1])
	}
	if strings.Contains(d.Reglas[1].Texto, "Preguntas") || strings.Contains(d.Reglas[1].Texto, "P-01") {
		t.Fatalf("otro título cierra la regla: %q", d.Reglas[1].Texto)
	}
}

func TestParseDomainCodeBlock(t *testing.T) {
	doc := "### RN-01: Formato del archivo\nEl archivo empieza así:\n\n```\n# encabezado del CSV\n## RN-99 no es una regla\nfecha;monto\n```\n\n- Fuente: requerimiento\n\n### RN-02: Otra\nTexto.\n- Fuente: requerimiento\n"
	d, errs := ParseDomain([]byte(doc))
	if len(errs) != 0 || len(d.Reglas) != 2 {
		t.Fatalf("un # dentro de un bloque de código no corta la regla: %+v %v", d.Reglas, errs)
	}
	if !strings.Contains(d.Reglas[0].Texto, "fecha;monto") || d.Reglas[0].Fuente != "requerimiento" {
		t.Fatalf("regla con código: %+v", d.Reglas[0])
	}
	if _, errs := ParseDomain([]byte("### RN-01: a\nx\n~~~\n# sin cerrar\n- Fuente: y\n")); len(errs) == 0 || !strings.Contains(errs[len(errs)-1].Error(), "no se cierra") {
		t.Fatalf("bloque sin cerrar: %v", errs)
	}
}

func TestParseDomainErrors(t *testing.T) {
	for name, tc := range map[string]struct{ doc, want string }{
		"sin reglas":       {"# Dominio\n\nnada\n", "no hay reglas"},
		"repetida":         {"### RN-01: a\nx\n- Fuente: y\n### RN-01: b\nz\n- Fuente: w\n", "RN-01 está repetida"},
		"sin nombre":       {"### RN-01\nx\n- Fuente: y\n", "no tiene nombre"},
		"sin texto":        {"### RN-01: a\n- Fuente: y\n", "no dice cuál es la regla"},
		"sin fuente":       {"### RN-01: a\nx\n", "no tiene fuente"},
		"título mal":       {"## RN-01: a\nx\n- Fuente: y\n", "título de regla mal escrito"},
		"número muy corto": {"### RN-1: a\nx\n- Fuente: y\n", "título de regla mal escrito"},
	} {
		_, errs := ParseDomain([]byte(tc.doc))
		joined := ""
		for _, e := range errs {
			joined += e.Error() + "\n"
		}
		if !strings.Contains(joined, tc.want) {
			t.Errorf("%s: %q, se esperaba %q", name, joined, tc.want)
		}
	}
}

func TestRuleRefsAndCoverage(t *testing.T) {
	if got := strings.Join(RuleRefs("Cumple RN-02 y RN-01; otra vez RN-02. No es XRN-03 ni RN-4."), ","); got != "RN-01,RN-02" {
		t.Fatalf("RuleRefs: %q", got)
	}
	d, _ := ParseDomain([]byte(domainOK))
	cov := Coverage(d, []Story{
		{ID: "EP-01-H1", Criterios: []string{"Dado un pago conciliado (RN-01)", "otra vez RN-01"}},
		{ID: "EP-01-H2", Titulo: "Montos (RN-01)", Criterios: []string{"RN-09 no existe"}},
	})
	if strings.Join(cov["RN-01"], ",") != "EP-01-H1,EP-01-H2" || len(cov["RN-02"]) != 0 {
		t.Fatalf("cobertura: %v", cov)
	}
	if _, ok := cov["RN-09"]; ok {
		t.Fatal("una regla que no existe no entra en la cobertura")
	}
}

func TestValidateDomainRefs(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("prd.md", "- [ ] Dado un pago (RN-01), cuando...\n- [ ] RN-07 también\n")
	stories := []Story{{ID: "EP-01-H1", Criterios: []string{"RN-02 se cumple", "RN-08"}}}

	// Sin dominio.md, citar una regla es un error.
	errs := checkDomainRefs(dir, stories)
	if len(errs) != 2 || !strings.Contains(errs[0].Error(), "pero no hay dominio.md") {
		t.Fatalf("sin dominio: %v", errs)
	}

	write("dominio.md", domainOK)
	errs = checkDomainRefs(dir, stories)
	var msgs []string
	for _, e := range errs {
		msgs = append(msgs, e.Error())
	}
	got := strings.Join(msgs, "\n")
	if len(errs) != 2 || !strings.Contains(got, "prd.md cita RN-07, que no está en dominio.md") || !strings.Contains(got, "stories.json: EP-01-H1 cita RN-08") {
		t.Fatalf("con dominio: %s", got)
	}

	// El PRD de un incremento también se revisa.
	write("features/reembolsos/prd.md", "- [ ] Dado un reembolso (RN-11)\n")
	if errs := checkDomainRefs(dir, nil); len(errs) != 2 || !strings.Contains(errs[1].Error(), "features/reembolsos/prd.md cita RN-11") {
		t.Fatalf("PRD de un incremento: %v", errs)
	}
	if err := os.RemoveAll(filepath.Join(dir, "features")); err != nil {
		t.Fatal(err)
	}

	write("dominio.md", "### RN-01: a\nx\n")
	if errs := checkDomainRefs(dir, nil); len(errs) == 0 || !strings.Contains(errs[0].Error(), "dominio.md: RN-01 no tiene fuente") {
		t.Fatalf("errores del dominio: %v", errs)
	}

	if err := os.Remove(filepath.Join(dir, "dominio.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "dominio.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if errs := checkDomainRefs(dir, nil); len(errs) != 1 {
		t.Fatalf("un dominio.md que no se puede leer: %v", errs)
	}
}

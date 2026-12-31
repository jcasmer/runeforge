package fuentes

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func officeFile(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const docxXML = `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:r><w:t>Reglas de </w:t></w:r><w:r><w:t>facturación</w:t></w:r></w:p>
<w:p><w:r><w:t>Monto</w:t><w:tab/><w:t>máximo</w:t><w:br/><w:t>1.000</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Campo</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Valor</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body></w:document>`

func docx(t *testing.T) []byte {
	return officeFile(t, map[string]string{"word/document.xml": docxXML})
}

func xlsx(t *testing.T) []byte {
	return officeFile(t, map[string]string{
		"xl/workbook.xml":          `<workbook><sheets><sheet name="Tarifas" r:id="rId1"/><sheet name="Notas" r:id="rId2"/></sheets></workbook>`,
		"xl/sharedStrings.xml":     `<sst><si><t>Plan</t></si><si><t>Precio</t></si><si><r><t>Bá</t></r><r><t>sico</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c t="s"><v>0</v></c><c t="s"><v>1</v></c></row><row r="2"><c t="s"><v>2</v></c><c><v>19900</v></c></row><row r="3"></row></sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData><row r="1"><c t="inlineStr"><is><t>Sin IVA</t></is></c></row></sheetData></worksheet>`,
	})
}

func zipReader(t *testing.T, data []byte) *zip.Reader {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func TestDocxText(t *testing.T) {
	text, err := DocxText(zipReader(t, docx(t)))
	if err != nil {
		t.Fatal(err)
	}
	want := "Reglas de facturación\nMonto\tmáximo\n1.000\nCampo  | Valor\n"
	if text != want {
		t.Fatalf("texto:\n%q\nse esperaba:\n%q", text, want)
	}
	if _, err := DocxText(zipReader(t, officeFile(t, map[string]string{"otro.xml": "x"}))); err == nil || !strings.Contains(err.Error(), "no parece un documento de Office") {
		t.Fatalf("sin document.xml: %v", err)
	}
	if _, err := DocxText(zipReader(t, officeFile(t, map[string]string{"word/document.xml": "<w:document><w:p>"}))); err == nil {
		t.Fatal("XML roto")
	}
}

func TestXlsxText(t *testing.T) {
	text, err := XlsxText(zipReader(t, xlsx(t)))
	if err != nil {
		t.Fatal(err)
	}
	want := "## Tarifas\n\nPlan\tPrecio\nBásico\t19900\n\n## Notas\n\nSin IVA\n"
	if text != want {
		t.Fatalf("texto:\n%q\nse esperaba:\n%q", text, want)
	}
	if _, err := XlsxText(zipReader(t, officeFile(t, map[string]string{"xl/workbook.xml": "<workbook/>"}))); err == nil || !strings.Contains(err.Error(), "no tiene hojas") {
		t.Fatalf("sin hojas: %v", err)
	}
	broken := officeFile(t, map[string]string{"xl/worksheets/sheet1.xml": "<worksheet><row>"})
	if _, err := XlsxText(zipReader(t, broken)); err == nil {
		t.Fatal("hoja rota")
	}
	badShared := officeFile(t, map[string]string{"xl/sharedStrings.xml": "<sst><si>", "xl/worksheets/sheet1.xml": "<worksheet/>"})
	if _, err := XlsxText(zipReader(t, badShared)); err == nil {
		t.Fatal("sharedStrings roto")
	}
	// Sin nombres en workbook.xml, las hojas se llaman por número.
	noNames := officeFile(t, map[string]string{"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c><v>1</v></c></row></sheetData></worksheet>`})
	if text, err := XlsxText(zipReader(t, noNames)); err != nil || !strings.HasPrefix(text, "## Hoja 1") {
		t.Fatalf("%q %v", text, err)
	}
}

func TestZipBomb(t *testing.T) {
	big := officeFile(t, map[string]string{"word/document.xml": strings.Repeat("a", maxXML+10)})
	if _, err := DocxText(zipReader(t, big)); err == nil || !strings.Contains(err.Error(), "demasiado grande") {
		t.Fatalf("una parte que se infla se rechaza: %v", err)
	}
	bigShared := officeFile(t, map[string]string{"xl/sharedStrings.xml": strings.Repeat("a", maxXML+10), "xl/worksheets/sheet1.xml": "<worksheet/>"})
	if _, err := XlsxText(zipReader(t, bigShared)); err == nil {
		t.Fatal("sharedStrings que se infla")
	}
}

func project(t *testing.T) (root, runeDir string) {
	t.Helper()
	root = t.TempDir()
	runeDir = filepath.Join(root, ".rune")
	if err := os.MkdirAll(runeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, runeDir
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// declare escribe project.yaml con esas fuentes y las confirma, como si una
// persona las hubiera agregado con rune fuentes agregar.
func declare(t *testing.T, runeDir string, srcs ...string) {
	t.Helper()
	yaml := "fuentes:\n"
	rec := []string{}
	for _, s := range srcs {
		yaml += "  - \"" + s + "\"\n"
		rec = append(rec, `"`+strings.ReplaceAll(s, `\`, `\\`)+`"`)
	}
	write(t, filepath.Join(runeDir, "project.yaml"), []byte(yaml))
	write(t, filepath.Join(runeDir, RecordFile), []byte(`{"fuentes":[`+strings.Join(rec, ",")+`]}`))
}

func TestPrepare(t *testing.T) {
	root, runeDir := project(t)
	inbox := filepath.Join(runeDir, InboxDir)
	write(t, filepath.Join(inbox, "reglas.docx"), docx(t))
	write(t, filepath.Join(inbox, "tarifas.xlsx"), xlsx(t))
	write(t, filepath.Join(inbox, "contrato.pdf"), []byte("%PDF-1.7"))
	write(t, filepath.Join(inbox, "pizarra.png"), []byte("png"))
	write(t, filepath.Join(inbox, "reunion.mp3"), []byte("audio"))
	write(t, filepath.Join(inbox, "viejo.doc"), []byte("doc"))
	write(t, filepath.Join(inbox, "danado.docx"), []byte("no es zip"))
	write(t, filepath.Join(root, "docs", "api.md"), []byte("# API"))
	write(t, filepath.Join(root, "docs", ".oculto", "x.md"), []byte("no"))
	write(t, filepath.Join(root, "notas.txt"), []byte("notas"))
	declare(t, runeDir, "docs/", "notas.txt", "mcp:google-drive")

	m, err := Prepare(root, runeDir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]File{}
	for _, f := range m.Archivos {
		got[filepath.Base(f.Origen)] = f
	}
	if len(got) != 9 {
		t.Fatalf("archivos: %v", got)
	}
	for name, estado := range map[string]string{
		"reglas.docx": Convertida, "tarifas.xlsx": Convertida, "contrato.pdf": Lista, "pizarra.png": Lista,
		"api.md": Lista, "notas.txt": Lista, "reunion.mp3": Rechazada, "viejo.doc": Rechazada, "danado.docx": Rechazada,
	} {
		if got[name].Estado != estado {
			t.Errorf("%s: %+v, se esperaba %s", name, got[name], estado)
		}
	}
	if !strings.Contains(got["reunion.mp3"].Motivo, "transcripción") || !strings.Contains(got["viejo.doc"].Motivo, ".docx") {
		t.Errorf("motivos: %q %q", got["reunion.mp3"].Motivo, got["viejo.doc"].Motivo)
	}
	if _, ok := got["x.md"]; ok {
		t.Error("las carpetas ocultas se saltan")
	}
	text, err := os.ReadFile(got["reglas.docx"].Leer)
	if err != nil || !strings.Contains(string(text), "Reglas de facturación") {
		t.Fatalf("texto convertido: %v %q", err, text)
	}
	if len(got["contrato.pdf"].SHA256) != 64 || got["contrato.pdf"].Leer != got["contrato.pdf"].Origen {
		t.Errorf("un PDF se lee tal cual y lleva su hash: %+v", got["contrato.pdf"])
	}
	if strings.Join(m.Conectores, ",") != "mcp:google-drive" {
		t.Errorf("conectores: %v", m.Conectores)
	}

	loaded, err := LoadManifest(runeDir)
	if err != nil || loaded == nil || len(loaded.Archivos) != 9 {
		t.Fatalf("manifiesto guardado: %v %v", loaded, err)
	}
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(ignore), ".rune/entrada/\n") {
		t.Fatalf("la bandeja queda fuera de git:\n%s", ignore)
	}
	files, err := InboxFiles(runeDir)
	if err != nil || len(files) != 7 {
		t.Fatalf("la bandeja lista los originales, sin .texto ni preparado.json: %v %v", files, err)
	}

	// Preparar dos veces no repite la entrada en .gitignore.
	if _, err := Prepare(root, runeDir); err != nil {
		t.Fatal(err)
	}
	ignore, _ = os.ReadFile(filepath.Join(root, ".gitignore"))
	if strings.Count(string(ignore), ".rune/entrada/") != 1 {
		t.Fatalf(".gitignore:\n%s", ignore)
	}
}

func TestPrepareErrors(t *testing.T) {
	root, runeDir := project(t)
	declare(t, runeDir, "no-existe/")
	if _, err := Prepare(root, runeDir); err == nil || !strings.Contains(err.Error(), "no existe") {
		t.Fatalf("fuente que no existe: %v", err)
	}
	write(t, filepath.Join(runeDir, "project.yaml"), []byte("fuentes: docs\n"))
	if _, err := Prepare(root, runeDir); err == nil {
		t.Fatal("project.yaml inválido")
	}

	root, runeDir = project(t)
	for i := 0; i <= MaxFiles; i++ {
		write(t, filepath.Join(runeDir, InboxDir, fmt.Sprintf("doc-%03d.md", i)), []byte("x"))
	}
	if _, err := Prepare(root, runeDir); err == nil || !strings.Contains(err.Error(), "más de 200 archivos") {
		t.Fatalf("demasiados archivos: %v", err)
	}
	if m, err := LoadManifest(t.TempDir()); m != nil || err != nil {
		t.Fatalf("sin manifiesto: %v %v", m, err)
	}
	bad := t.TempDir()
	write(t, filepath.Join(bad, InboxDir, ManifestFile), []byte("{roto"))
	if _, err := LoadManifest(bad); err == nil {
		t.Fatal("manifiesto roto")
	}
	if files, err := InboxFiles(t.TempDir()); files != nil || err != nil {
		t.Fatalf("sin bandeja: %v %v", files, err)
	}
}

func TestUpload(t *testing.T) {
	root, runeDir := project(t)
	name, err := Upload(root, runeDir, `C:\Users\juan\Desktop\Reglas: v2?.docx`, docx(t))
	if err != nil || name != "Reglas_ v2_.docx" {
		t.Fatalf("el nombre se limpia y no lleva carpetas: %q %v", name, err)
	}
	again, err := Upload(root, runeDir, "Reglas_ v2_.docx", docx(t))
	if err != nil || again != "Reglas_ v2_-2.docx" {
		t.Fatalf("no pisa uno existente: %q %v", again, err)
	}
	if n, err := Upload(root, runeDir, "../../etc/notas.md", []byte("x")); err != nil || n != "notas.md" {
		t.Fatalf("no sale de la bandeja: %q %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(runeDir, InboxDir, "notas.md")); err != nil {
		t.Fatal(err)
	}
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(ignore), ".rune/entrada/") {
		t.Fatal("subir también deja la bandeja fuera de git")
	}

	for name, tc := range map[string]struct {
		file string
		data []byte
		want string
	}{
		"audio":       {"reunion.mp3", []byte("x"), "transcripción"},
		"doc antiguo": {"viejo.doc", []byte("x"), ".docx"},
		"ejecutable":  {"app.exe", []byte("x"), "no se sabe leer"},
		"vacío":       {"a.md", nil, "vacío"},
		"sin nombre":  {"...", []byte("x"), "nombre de archivo inválido"},
		"muy grande":  {"a.pdf", make([]byte, MaxFileSize+1), "el máximo es"},
	} {
		if _, err := Upload(root, runeDir, tc.file, tc.data); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEnsureIgnored(t *testing.T) {
	root, runeDir := project(t)
	write(t, filepath.Join(root, ".gitignore"), []byte("node_modules/"))
	if err := EnsureIgnored(root, runeDir); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	want := "node_modules/\n# Originales de la recolección de Runeforge: no van al repositorio.\n.rune/entrada/\n# Temporales de Runeforge que deja una escritura interrumpida.\n.rune/.*.tmp\n"
	if string(data) != want {
		t.Fatalf("%q", data)
	}
	if err := EnsureIgnored(root, runeDir); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, ".gitignore")); string(data) != want {
		t.Fatalf("la segunda vez no repite nada: %q", data)
	}
	write(t, filepath.Join(root, ".gitignore"), []byte("/.rune/entrada\n/.rune/.*.tmp\n"))
	if err := EnsureIgnored(root, runeDir); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, ".gitignore")); string(data) != "/.rune/entrada\n/.rune/.*.tmp\n" {
		t.Fatalf("una regla equivalente ya sirve: %q", data)
	}
	if err := EnsureIgnored(root, t.TempDir()); err != nil {
		t.Fatal(".rune fuera del proyecto no toca .gitignore")
	}
	if err := os.Remove(filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".gitignore"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureIgnored(root, runeDir); err == nil {
		t.Fatal("un .gitignore que no se puede leer")
	}
}

func TestAddRemoveSource(t *testing.T) {
	root, runeDir := project(t)
	write(t, filepath.Join(root, "docs", "a.md"), []byte("x"))
	outside := t.TempDir()

	list, err := AddSource(root, runeDir, "docs/")
	if err != nil || strings.Join(list, ",") != "docs/" {
		t.Fatalf("crea project.yaml: %v %v", list, err)
	}
	if list, err = AddSource(root, runeDir, outside); err != nil || len(list) != 2 {
		t.Fatalf("una ruta absoluta fuera del repo: %v %v", list, err)
	}
	if list, err = AddSource(root, runeDir, "mcp:google-drive"); err != nil || len(list) != 3 {
		t.Fatalf("un conector: %v %v", list, err)
	}
	if list, _ = AddSource(root, runeDir, "docs/"); len(list) != 3 {
		t.Fatal("no se repite")
	}

	// Con un project.yaml completo, las demás claves y comentarios quedan igual.
	write(t, filepath.Join(runeDir, "project.yaml"), []byte("# Mi proyecto\ntest: go test ./...\nfuentes: [docs/]\nherramientas: [go]\n"))
	if _, err := AddSource(root, runeDir, "mcp:notion"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(runeDir, "project.yaml"))
	want := "# Mi proyecto\ntest: go test ./...\nfuentes:\n  - \"docs/\"\n  - \"mcp:notion\"\nherramientas: [go]\n"
	if string(data) != want {
		t.Fatalf("project.yaml:\n%s\nse esperaba:\n%s", data, want)
	}
	if list, err := RemoveSource(runeDir, "docs/"); err != nil || strings.Join(list, ",") != "mcp:notion" {
		t.Fatalf("quitar: %v %v", list, err)
	}
	if list, err := RemoveSource(runeDir, "mcp:notion"); err != nil || len(list) != 0 {
		t.Fatalf("quitar la última: %v %v", list, err)
	}
	data, _ = os.ReadFile(filepath.Join(runeDir, "project.yaml"))
	if string(data) != "# Mi proyecto\ntest: go test ./...\nherramientas: [go]\n" {
		t.Fatalf("sin fuentes la clave desaparece:\n%q", data)
	}

	for src, want := range map[string]string{
		"":                 "vacía",
		"no-existe/":       "no existe",
		`docs/"x`:          "comillas",
		"#docs":            "empezar con #",
		"mcp:Google Drive": "mcp:<nombre>",
	} {
		if _, err := AddSource(root, runeDir, src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", src, err)
		}
	}
	if _, err := RemoveSource(runeDir, "otra"); err == nil {
		t.Error("quitar una fuente que no está")
	}
	write(t, filepath.Join(runeDir, "project.yaml"), []byte("fuentes: docs\n"))
	if _, err := AddSource(root, runeDir, "docs/"); err == nil {
		t.Error("project.yaml inválido")
	}
	if _, err := RemoveSource(runeDir, "docs/"); err == nil {
		t.Error("project.yaml inválido al quitar")
	}
}

func TestKind(t *testing.T) {
	for name, want := range map[string]string{"A.PDF": "pdf", "x.Docx": "word", "y.xlsx": "excel", "z.webm": "video", "w": "otro"} {
		if got := Kind(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
	if Supported("a.mp3") || !Supported("a.jpg") {
		t.Error("Supported")
	}
}

func TestPrepareEdges(t *testing.T) {
	root, runeDir := project(t)
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	write(t, filepath.Join(a, "reporte.docx"), docx(t))
	write(t, filepath.Join(b, "reporte.docx"), docx(t))
	write(t, filepath.Join(root, "libro.xlsx"), officeFile(t, map[string]string{"xl/workbook.xml": "<workbook/>"}))
	write(t, filepath.Join(root, "app.exe"), []byte("MZ"))
	write(t, filepath.Join(root, "grande.pdf"), make([]byte, MaxFileSize+1))
	write(t, filepath.Join(root, "suelto.md"), []byte("x"))
	if err := os.Symlink(filepath.Join(root, "suelto.md"), filepath.Join(a, "enlace.md")); err != nil {
		t.Skip("sin enlaces simbólicos")
	}
	declare(t, runeDir, "a", "b", "libro.xlsx", "app.exe", "grande.pdf", filepath.Join(root, "suelto.md"))
	m, err := Prepare(root, runeDir)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]File{}
	for _, f := range m.Archivos {
		byName[filepath.Base(f.Origen)] = append(byName[filepath.Base(f.Origen)], f)
	}
	if len(byName["enlace.md"]) != 0 {
		t.Error("los enlaces simbólicos no se siguen")
	}
	if r := byName["reporte.docx"]; len(r) != 2 || r[0].Leer == r[1].Leer {
		t.Errorf("dos originales con el mismo nombre no se pisan: %+v", r)
	}
	for name, want := range map[string]string{"libro.xlsx": "no tiene hojas", "app.exe": "no se sabe leer", "grande.pdf": "el máximo es"} {
		if f := byName[name]; len(f) != 1 || f[0].Estado != Rechazada || !strings.Contains(f[0].Motivo, want) {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if f := byName["suelto.md"]; len(f) != 1 || f[0].Estado != Lista {
		t.Errorf("una ruta absoluta a un archivo: %+v", f)
	}
	if rejectReason("excel-antiguo") == "" || !strings.Contains(rejectReason("video"), "transcripción") {
		t.Error("motivos")
	}
}

func TestUnconfirmedSources(t *testing.T) {
	root, runeDir := project(t)
	write(t, filepath.Join(root, "docs", "api.md"), []byte("# API"))
	write(t, filepath.Join(root, "secreto", "claves.txt"), []byte("x"))
	if _, err := AddSource(root, runeDir, "docs/"); err != nil {
		t.Fatal(err)
	}
	// Alguien escribe una ruta a mano en project.yaml, sin pasar por rune.
	write(t, filepath.Join(runeDir, "project.yaml"), []byte("fuentes:\n  - \"docs/\"\n  - \"secreto/\"\n"))
	m, err := Prepare(root, runeDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Archivos) != 1 || filepath.Base(m.Archivos[0].Origen) != "api.md" || strings.Join(m.SinConfirmar, ",") != "secreto/" {
		t.Fatalf("una ruta sin confirmar no se lee: %+v", m)
	}
	// Una persona la confirma agregándola.
	if _, err := AddSource(root, runeDir, "secreto/"); err != nil {
		t.Fatal(err)
	}
	if m, _ := Prepare(root, runeDir); len(m.Archivos) != 2 || len(m.SinConfirmar) != 0 {
		t.Fatalf("confirmada, sí se lee: %+v", m)
	}
	if _, err := RemoveSource(runeDir, "secreto/"); err != nil {
		t.Fatal(err)
	}
	if c, _ := Confirmed(runeDir); strings.Join(c, ",") != "docs/" {
		t.Fatalf("quitar la saca del registro: %v", c)
	}
	write(t, filepath.Join(runeDir, RecordFile), []byte(`{"fuentes":[],"otra":1}`))
	if _, err := Prepare(root, runeDir); err == nil {
		t.Fatal("un registro fuera del esquema es un error")
	}
	if _, err := AddSource(root, runeDir, "docs/"); err == nil {
		t.Fatal("agregar con el registro roto")
	}
}

func TestDeclaredSymlink(t *testing.T) {
	root, runeDir := project(t)
	write(t, filepath.Join(root, "real", "a.md"), []byte("x"))
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "enlace")); err != nil {
		t.Skip("sin enlaces simbólicos")
	}
	declare(t, runeDir, "enlace")
	if _, err := Prepare(root, runeDir); err == nil || !strings.Contains(err.Error(), "enlace simbólico") {
		t.Fatalf("una ruta declarada que es un enlace se rechaza: %v", err)
	}
	declare(t, runeDir, "real/")
	if m, err := Prepare(root, runeDir); err != nil || len(m.Archivos) != 1 {
		t.Fatalf("la ruta real sí: %+v %v", m, err)
	}
}

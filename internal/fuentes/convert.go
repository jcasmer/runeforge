package fuentes

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

// maxXML limita lo que se descomprime de cada parte de un .docx o .xlsx:
// un archivo pequeño puede inflarse a gigas (bomba zip).
const maxXML = 50 << 20

var errTooBig = errors.New("el documento descomprimido es demasiado grande")

func readZipPart(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		data, err := io.ReadAll(io.LimitReader(rc, maxXML+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxXML {
			return nil, errTooBig
		}
		return data, nil
	}
	return nil, fmt.Errorf("falta %s: no parece un documento de Office", name)
}

// DocxText extrae el texto de un .docx: párrafos, tabulaciones, saltos y
// tablas (celdas separadas por " | "). No interpreta macros ni objetos.
func DocxText(zr *zip.Reader) (string, error) {
	data, err := readZipPart(zr, "word/document.xml")
	if err != nil {
		return "", err
	}
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var b strings.Builder
	inText := false
	inCell := 0 // dentro de una celda, un párrafo no corta la fila
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("word/document.xml inválido: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tc":
				inCell++
			case "tab":
				b.WriteString("\t")
			case "br", "cr":
				b.WriteString("\n")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				if inCell > 0 {
					b.WriteString(" ")
				} else {
					b.WriteString("\n")
				}
			case "tc":
				inCell--
				b.WriteString(" | ")
			case "tr":
				b.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return tidy(b.String()), nil
}

// XlsxText extrae cada hoja de un .xlsx como filas separadas por
// tabulaciones, con el nombre de la hoja como título. Usa el valor guardado
// de cada celda: no recalcula fórmulas.
func XlsxText(zr *zip.Reader) (string, error) {
	var shared []string
	if data, err := readZipPart(zr, "xl/sharedStrings.xml"); err == nil {
		if shared, err = sharedStrings(data); err != nil {
			return "", err
		}
	} else if errors.Is(err, errTooBig) {
		return "", err
	}

	names := sheetNames(zr)
	var sheets []string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			sheets = append(sheets, f.Name)
		}
	}
	if len(sheets) == 0 {
		return "", errors.New("el libro no tiene hojas: no parece un .xlsx")
	}
	sort.Slice(sheets, func(i, j int) bool { return sheetNum(sheets[i]) < sheetNum(sheets[j]) })

	var b strings.Builder
	for i, name := range sheets {
		data, err := readZipPart(zr, name)
		if err != nil {
			return "", err
		}
		title := fmt.Sprintf("Hoja %d", i+1)
		if i < len(names) {
			title = names[i]
		}
		fmt.Fprintf(&b, "## %s\n\n", title)
		if err := sheetRows(&b, data, shared); err != nil {
			return "", fmt.Errorf("%s: %w", path.Base(name), err)
		}
		b.WriteString("\n")
	}
	return tidy(b.String()), nil
}

func sheetNum(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(path.Base(name), "sheet"), ".xml"))
	return n
}

func sharedStrings(data []byte) ([]string, error) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var out []string
	var cur strings.Builder
	inSI, inT := false, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("xl/sharedStrings.xml inválido: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "t":
				inT = inSI
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				out = append(out, cur.String())
				inSI = false
			case "t":
				inT = false
			}
		case xml.CharData:
			if inT {
				cur.Write(t)
			}
		}
	}
}

func sheetNames(zr *zip.Reader) []string {
	data, err := readZipPart(zr, "xl/workbook.xml")
	if err != nil {
		return nil
	}
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var names []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return names
		}
		if t, ok := tok.(xml.StartElement); ok && t.Name.Local == "sheet" {
			for _, a := range t.Attr {
				if a.Name.Local == "name" {
					names = append(names, a.Value)
				}
			}
		}
	}
}

func sheetRows(b *strings.Builder, data []byte, shared []string) error {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var row []string
	var cellType string
	var val strings.Builder
	inV, inRow := false, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("hoja inválida: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				inRow, row = true, nil
			case "c":
				cellType = ""
				val.Reset()
				for _, a := range t.Attr {
					if a.Name.Local == "t" {
						cellType = a.Value
					}
				}
			case "v", "t":
				inV = inRow
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t":
				inV = false
			case "c":
				v := val.String()
				if cellType == "s" {
					if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
						v = shared[i]
					}
				}
				row = append(row, strings.ReplaceAll(v, "\n", " "))
			case "row":
				if strings.TrimSpace(strings.Join(row, "")) != "" {
					b.WriteString(strings.Join(row, "\t") + "\n")
				}
				inRow = false
			}
		case xml.CharData:
			if inV {
				val.Write(t)
			}
		}
	}
}

// tidy quita espacios al final de cada línea y deja como máximo una línea en
// blanco seguida.
func tidy(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	blank := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " \t|")
		if strings.TrimSpace(l) == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

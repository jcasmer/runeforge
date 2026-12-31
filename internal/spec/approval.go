package spec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ApprovalsFile es el archivo de aprobaciones dentro de .rune.
const ApprovalsFile = "approvals.json"

// Stages son las etapas de la planeación que una persona aprueba, con el
// documento que aprueba en cada una. Una ruta que termina en / es una
// carpeta: se aprueba completa (el corpus de la recolección).
var Stages = map[string]string{
	"fuentes":      SourcesDir + "/",
	"dominio":      DomainFile,
	"prd":          "prd.md",
	"arquitectura": "architecture.md",
}

// StageNames son las etapas aprobables en el orden del flujo.
var StageNames = []string{"fuentes", "dominio", "prd", "arquitectura"}

func unknownStage(etapa string) error {
	return fmt.Errorf("etapa desconocida %q: se aprueban %s, y prd o arquitectura de un incremento con -feature", etapa, strings.Join(StageNames, ", "))
}

// Approval es una aprobación: quién aprobó qué versión del documento.
type Approval struct {
	Etapa   string    `json:"etapa"`
	Archivo string    `json:"archivo"`
	SHA256  string    `json:"sha256"`
	Por     string    `json:"por"`
	Fecha   time.Time `json:"fecha"`
	Nota    string    `json:"nota,omitempty"`
}

type approvalsFile struct {
	Aprobaciones []Approval `json:"aprobaciones"`
}

// ApprovalState dice si una etapa está aprobada.
type ApprovalState int

// Estados de una aprobación.
const (
	ApprovalMissing  ApprovalState = iota // nadie la aprobó
	ApprovalApproved                      // aprobada y el documento no cambió
	ApprovalStale                         // aprobada, pero el documento cambió después
)

// ParseApprovals lee approvals.json con esquema estricto.
func ParseApprovals(data []byte) ([]Approval, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f approvalsFile
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s inválido: %w", ApprovalsFile, err)
	}
	for i, a := range f.Aprobaciones {
		if _, ok := StageFile(a.Etapa); !ok {
			return nil, fmt.Errorf("%s: aprobación %d con etapa desconocida %q", ApprovalsFile, i, a.Etapa)
		}
		if len(a.SHA256) != 64 || a.Por == "" || a.Fecha.IsZero() {
			return nil, fmt.Errorf("%s: aprobación %d incompleta", ApprovalsFile, i)
		}
	}
	return f.Aprobaciones, nil
}

func loadApprovals(runeDir string) ([]Approval, error) {
	data, err := os.ReadFile(filepath.Join(runeDir, ApprovalsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseApprovals(data)
}

func docHash(runeDir, etapa string) (string, string, error) {
	file, ok := StageFile(etapa)
	if !ok {
		return "", "", unknownStage(etapa)
	}
	if strings.HasSuffix(file, "/") {
		dir := filepath.Join(runeDir, strings.TrimSuffix(file, "/"))
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			return file, "", fmt.Errorf("no existe .rune/%s: no hay nada que aprobar", file)
		}
		hash, n, err := dirHash(dir)
		if err != nil {
			return file, "", err
		}
		if n == 0 {
			return file, "", fmt.Errorf(".rune/%s está vacía", file)
		}
		return file, hash, nil
	}
	data, err := os.ReadFile(filepath.Join(runeDir, file))
	if errors.Is(err, os.ErrNotExist) {
		return file, "", fmt.Errorf("no existe .rune/%s: no hay nada que aprobar", file)
	}
	if err != nil {
		return file, "", err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return file, "", fmt.Errorf(".rune/%s está vacío", file)
	}
	sum := sha256.Sum256(data)
	return file, hex.EncodeToString(sum[:]), nil
}

// Approve registra que por aprobó la versión actual del documento de etapa.
func Approve(runeDir, etapa, por, nota string, now time.Time) (Approval, error) {
	file, hash, err := docHash(runeDir, etapa)
	if err != nil {
		return Approval{}, err
	}
	return approveHash(runeDir, etapa, file, hash, por, nota, now)
}

// ApproveFiles aprueba una etapa de carpeta con el hash de los archivos que
// ya se revisaron, no con una lectura nueva: lo aprobado es exactamente lo
// que se revisó.
func ApproveFiles(runeDir, etapa string, files map[string][]byte, por, nota string, now time.Time) (Approval, error) {
	file, ok := StageFile(etapa)
	if !ok {
		return Approval{}, unknownStage(etapa)
	}
	if !strings.HasSuffix(file, "/") {
		return Approval{}, fmt.Errorf("la etapa %s aprueba un archivo, no una carpeta", etapa)
	}
	if len(files) == 0 {
		return Approval{}, fmt.Errorf(".rune/%s está vacía", file)
	}
	return approveHash(runeDir, etapa, file, HashFiles(files), por, nota, now)
}

func approveHash(runeDir, etapa, file, hash, por, nota string, now time.Time) (Approval, error) {
	if strings.TrimSpace(por) == "" {
		return Approval{}, errors.New("falta quién aprueba")
	}
	list, err := loadApprovals(runeDir)
	if err != nil {
		return Approval{}, err
	}
	a := Approval{Etapa: etapa, Archivo: file, SHA256: hash, Por: strings.TrimSpace(por), Fecha: now.UTC(), Nota: strings.TrimSpace(nota)}
	list = append(list, a)
	out, err := json.MarshalIndent(approvalsFile{Aprobaciones: list}, "", "  ")
	if err != nil {
		return Approval{}, err
	}
	out = append(out, '\n')
	if err := WriteFileAtomic(filepath.Join(runeDir, ApprovalsFile), out, 0o644); err != nil {
		return Approval{}, err
	}
	return a, nil
}

// ApprovalStatus dice si la etapa está aprobada para la versión actual del
// documento. Devuelve la última aprobación de la etapa, si hay.
func ApprovalStatus(runeDir, etapa string) (Approval, ApprovalState, error) {
	if _, ok := StageFile(etapa); !ok {
		return Approval{}, 0, unknownStage(etapa)
	}
	list, err := loadApprovals(runeDir)
	if err != nil {
		return Approval{}, 0, err
	}
	var last *Approval
	for i := range list {
		if list[i].Etapa == etapa {
			last = &list[i]
		}
	}
	if last == nil {
		return Approval{}, ApprovalMissing, nil
	}
	_, hash, err := docHash(runeDir, etapa)
	if err != nil || hash != last.SHA256 {
		return *last, ApprovalStale, nil
	}
	return *last, ApprovalApproved, nil
}

// DocText devuelve lo que una persona revisa antes de aprobar una etapa: el
// documento, o el corpus completo en la etapa de fuentes.
func DocText(runeDir, etapa string) (string, error) {
	file, ok := StageFile(etapa)
	if !ok {
		return "", unknownStage(etapa)
	}
	if etapa == "fuentes" {
		return SourcesText(runeDir)
	}
	data, err := os.ReadFile(filepath.Join(runeDir, file))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

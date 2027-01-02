package spec

import "strings"

// Alcance de lo que un rol puede escribir. Sale de su lista tools en
// agents/: con Claude Code la aplica el propio agente; con otro agente, que
// no lee ese encabezado, la aplican los guardias por el rol de RUNE_ROL.
const (
	// EditAll: Write y Edit (desarrollador y QA).
	EditAll = "todo"
	// EditDocs: Write sin Edit. Solo escribe sus documentos en .rune/.
	EditDocs = "documentos"
	// EditNone: ni Write ni Edit (el tech lead revisa; no corrige).
	EditNone = "nada"
)

// RoleEdits es el alcance de escritura de cada rol.
var RoleEdits = map[string]string{
	"analista":      EditDocs,
	"ba":            EditDocs,
	"arquitecto":    EditDocs,
	"planificador":  EditDocs,
	"qa":            EditAll,
	"desarrollador": EditAll,
	"tech-lead":     EditNone,
}

// RoleEdit devuelve el alcance de un rol, con o sin el prefijo del plugin
// (rune:tech-lead). Un rol que no es de Runeforge, o ninguno (quien
// orquesta), no tiene límite propio: lo cubren las demás barreras.
func RoleEdit(agentType string) string {
	if i := strings.LastIndex(agentType, ":"); i >= 0 {
		agentType = agentType[i+1:]
	}
	if e, ok := RoleEdits[agentType]; ok {
		return e
	}
	return EditAll
}

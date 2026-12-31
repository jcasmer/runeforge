// Package runeforge expone los datos del manifiesto del plugin al código Go.
//
// La versión vive solo en .claude-plugin/plugin.json. Este paquete la embebe
// al compilar, así que el binario siempre dice la misma versión que el plugin.
package runeforge

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed .claude-plugin/plugin.json
var manifestJSON []byte

// Manifest son los campos del manifiesto que usa el código Go.
type Manifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// LoadManifest interpreta el manifiesto embebido.
func LoadManifest() (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		return Manifest{}, fmt.Errorf("plugin.json no es JSON válido: %w", err)
	}
	return m, nil
}

// Version devuelve la versión del plugin, o "desconocida" si el manifiesto
// no se puede leer.
func Version() string {
	m, err := LoadManifest()
	if err != nil || m.Version == "" {
		return "desconocida"
	}
	return m.Version
}

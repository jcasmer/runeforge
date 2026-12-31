package spec

import (
	"errors"
	"os"
	"path/filepath"
)

// WriteFileAtomic escribe data en path sin dejar nunca un archivo a medias:
// escribe un temporal en la misma carpeta y lo renombra. Si dos procesos
// escriben a la vez, queda completo el último, no una mezcla de los dos.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }() // no hace nada si ya se renombró
	_, werr := tmp.Write(data)
	err = errors.Join(werr, tmp.Sync(), tmp.Close())
	if err == nil {
		err = os.Chmod(name, perm)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	return err
}

package spec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "approvals.json")
	for _, data := range []string{"uno\n", "dos\n"} {
		if err := WriteFileAtomic(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(path); string(got) != data {
			t.Fatalf("quedó %q, se esperaba %q", got, data)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("no deben quedar temporales: %v", entries)
	}
	if err := WriteFileAtomic(filepath.Join(dir, "no", "existe.json"), nil, 0o644); err == nil {
		t.Fatal("una carpeta que no existe")
	}
	if err := os.Mkdir(filepath.Join(dir, "carpeta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(filepath.Join(dir, "carpeta"), []byte("x"), 0o644); err == nil {
		t.Fatal("no se reemplaza una carpeta por un archivo")
	}
}

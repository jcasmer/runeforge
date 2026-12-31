---
name: go-testing
description: Pruebas en Go con table cases y t.Run, mocks de puertos y casos de error. Úsala al escribir pruebas a partir de criterios de aceptación o al probar código hexagonal.
---

# Pruebas en Go

## Forma estándar: pruebas de tabla
```go
func TestConciliar(t *testing.T) {
	tests := []struct {
		name    string
		input   Pago
		want    Estado
		wantErr error
	}{
		{"pago que coincide", Pago{Monto: 100}, Conciliado, nil},
		{"monto distinto", Pago{Monto: 90}, Pendiente, nil},
		{"pago sin referencia", Pago{}, "", ErrSinReferencia},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Conciliar(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, se esperaba %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("estado = %v, se esperaba %v", got, tt.want)
			}
		})
	}
}
```

## Reglas
- El `name` de cada caso dice el criterio que prueba, en el idioma del criterio.
- Cada criterio de aceptación tiene al menos un caso, y los errores esperables tienen el suyo.
- Prueba comportamiento observable, no detalles internos.
- Los casos de uso se prueban con implementaciones falsas de sus puertos, escritas a mano y pequeñas. No hace falta una librería de mocks.
- Los archivos de datos van en `testdata/`.
- `t.Helper()` en las funciones auxiliares; `t.TempDir()` para archivos temporales.
- Una prueba no depende del orden ni del resultado de otra.

## Escribir pruebas antes de implementar
- La prueba debe fallar por falta del comportamiento, no por un error de compilación ajeno.
- Si necesitas una firma para compilar, crea la función vacía, sin lógica.

# Dominio: conciliación de pagos

Lo escribe el analista a partir del contexto. Una persona lo aprueba antes del PRD.

## Glosario

- **Pago**: dinero que el sistema espera recibir, con una referencia y un monto.
- **Movimiento**: una línea del extracto bancario.
- **Conciliar**: asociar un pago con el movimiento que lo respalda.

## Reglas de negocio

### RN-01: Todo pago nuevo empieza pendiente

Un pago recién guardado tiene el estado de conciliación pendiente hasta que se concilie.

- Fuente: requerimiento
- Ejemplo: se guarda el pago P-1; su estado es pendiente.

### RN-02: Se concilia con la misma referencia y el mismo monto

Un pago queda conciliado solo con un movimiento que tenga su misma referencia y su mismo monto. Con la misma referencia y otro monto queda pendiente, con el motivo "monto distinto".

- Fuente: requerimiento
- Ejemplo: P-1 por 100.00 con referencia ABC concilia con el movimiento ABC por 100.00, y no con ABC por 99.90.

## Preguntas abiertas

- P-01: ¿Qué pasa si dos movimientos tienen la misma referencia y el mismo monto?

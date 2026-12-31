---
name: go-hexagonal
description: Arquitectura hexagonal en Go (puertos y adaptadores). Úsala al diseñar o modificar servicios Go donde el dominio no debe depender de bases de datos, HTTP ni proveedores externos.
---

# Arquitectura hexagonal en Go

## Regla central
Las dependencias apuntan hacia el dominio. El dominio no importa paquetes de infraestructura (bases de datos, HTTP, colas, SDKs de terceros).

## Estructura de referencia
```text
internal/
  domain/        entidades, reglas y errores de negocio; sin dependencias externas
  ports/         interfaces que el dominio necesita (repositorios, notificadores)
  app/           casos de uso: orquestan el dominio a través de los puertos
  adapters/
    postgres/    implementa puertos de persistencia
    http/        traduce HTTP a casos de uso
cmd/<servicio>/  arma las dependencias y arranca
```
Si el repositorio ya tiene otra estructura hexagonal, respétala en lugar de esta.

## Cómo aplicarla
- Define la interfaz en el lado que la usa (el caso de uso), no en el adaptador.
- Mantén las interfaces pequeñas: uno a tres métodos.
- Los casos de uso reciben sus puertos por constructor, nunca como variables globales.
- Convierte los errores de infraestructura en errores de dominio en el adaptador; el dominio no conoce `sql.ErrNoRows`.
- Los DTO de HTTP y los modelos de base de datos no salen de sus adaptadores.

## Señales de que algo está mal
- `internal/domain` importa `database/sql`, `net/http` o un SDK.
- Un caso de uso construye su propio cliente de base de datos.
- Un handler HTTP contiene reglas de negocio.

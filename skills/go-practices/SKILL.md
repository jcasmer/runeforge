---
name: go-practices
description: Buenas prácticas de backend en Go - errores con contexto, context.Context, concurrencia segura, logging estructurado y configuración. Úsala al escribir o revisar cualquier código Go de servidor.
---

# Buenas prácticas de backend en Go

## Errores
- Envuelve con contexto: `fmt.Errorf("guardar pago %s: %w", id, err)`.
- Compara con `errors.Is` y `errors.As`, nunca comparando el texto del error.
- Maneja cada error una sola vez: o lo devuelves, o lo registras y decides; no ambas cosas.
- Nada de `panic` para errores esperables.

## Context
- `ctx context.Context` es el primer parámetro de toda función que hace I/O o puede tardar.
- No guardes un context en un struct.
- Respeta la cancelación: pasa el ctx a la base de datos, HTTP y colas.

## Concurrencia
- Toda goroutine tiene un dueño que sabe cuándo termina. Usa `errgroup` para grupos con error.
- Protege el estado compartido con un mutex o, mejor, no lo compartas: comunica por canales.
- Ejecuta las pruebas con `-race` cuando haya concurrencia.

## Logging y configuración
- Logging estructurado con `log/slog`, con campos, no con cadenas formateadas.
- Nunca registres secretos, tokens ni datos personales completos.
- La configuración entra por variables de entorno, se valida al arrancar y falla rápido si falta algo.

## Estilo
- Nombres cortos en alcance corto, descriptivos en alcance largo.
- Funciones que hacen una cosa; si una función necesita un comentario por bloque, pártela.
- Devuelve estructuras, acepta interfaces.

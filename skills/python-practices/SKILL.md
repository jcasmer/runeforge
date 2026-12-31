---
name: python-practices
description: Buenas prácticas de backend en Python - tipado, estructura del proyecto, errores, logging, async y configuración. Úsala al escribir o revisar cualquier código Python de servidor.
---

# Buenas prácticas de backend en Python

## Estructura
```text
src/<paquete>/
  domain/      reglas de negocio y modelos; sin dependencias de infraestructura
  ports.py     interfaces (Protocol) que el dominio necesita
  app/         casos de uso
  adapters/    base de datos, HTTP, proveedores externos
tests/
pyproject.toml
```
Si el repositorio ya tiene otra estructura, respétala.

## Tipado
- Anota todas las funciones públicas: parámetros y retorno.
- Define los puertos con `typing.Protocol`, no con clases base abstractas, salvo que el proyecto ya use ABC.
- Modelos de dominio con `dataclass(frozen=True)` o Pydantic; nada de diccionarios sueltos cruzando capas.
- El código debe pasar el verificador de tipos del proyecto (mypy o pyright).

## Errores
- Excepciones propias del dominio (`class PagoNoEncontrado(Exception)`), no `Exception` genérica.
- Encadena con `raise NuevoError(...) from err` para no perder la causa.
- Nunca `except:` ni `except Exception: pass`.

## Async
- Si el proyecto es async, toda la cadena de I/O es async; no mezcles llamadas bloqueantes dentro de una corrutina.
- Para tareas concurrentes usa `asyncio.TaskGroup`.

## Logging y configuración
- `logging` con campos estructurados; nunca `print` en código de servidor.
- Nunca registres secretos ni datos personales completos.
- Configuración por variables de entorno, validada al arrancar (por ejemplo con `pydantic-settings`).
- Montos con `decimal.Decimal`, nunca con `float`.

## Estilo y herramientas
- Formato y lint con las herramientas del proyecto (por ejemplo `ruff`). Los hooks las ejecutan; no formatees a mano.
- `pathlib.Path` en lugar de concatenar rutas.
- Dependencias declaradas en `pyproject.toml` con versiones acotadas.

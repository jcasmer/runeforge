---
name: python-fastapi
description: APIs con FastAPI - routers, modelos Pydantic, inyección de dependencias con Depends, manejo de errores y pruebas. Úsala al crear o modificar endpoints HTTP en Python.
---

# APIs con FastAPI

## Organización
- Un `APIRouter` por recurso, en `adapters/http/`. El `main.py` solo arma la app e incluye los routers.
- Los handlers traducen HTTP a casos de uso: validan la entrada, llaman al caso de uso y arman la respuesta. Sin reglas de negocio.

## Modelos
- Modelos Pydantic separados para la entrada (`PagoCrear`) y la salida (`PagoRespuesta`). La salida nunca expone campos internos.
- Declara `response_model` en cada endpoint.
- Montos con `Decimal`.

## Dependencias
- Los puertos llegan a los handlers con `Depends`. Así las pruebas los reemplazan con `app.dependency_overrides`.
- Sesiones de base de datos y clientes como dependencias con `yield`, para cerrarlos siempre.
- La autenticación y el tenant de quien llama también son dependencias, y todo endpoint que lee datos de un cliente las usa.

## Errores
- Las excepciones de dominio se traducen a HTTP en un solo lugar, con `app.exception_handler`, no con `try` en cada handler.
- Códigos correctos: 404 si no existe, 409 si hay conflicto, 422 si la entrada no es válida.
- Los mensajes de error no revelan detalles internos ni trazas.

## Async
- Handlers `async def` cuando la cadena de I/O es async; `def` si usan librerías bloqueantes.

## Pruebas
- `TestClient` (o `httpx.AsyncClient`) contra la app, con los puertos reemplazados por dobles mediante `dependency_overrides`.
- Un caso por criterio de aceptación y uno por cada error esperable.

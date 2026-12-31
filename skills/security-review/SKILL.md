---
name: security-review
description: Revisión de seguridad de un diff - secretos, inyección, autorización, datos sensibles y prompt injection. Úsala al revisar un PR o antes de aprobar una historia.
---

# Revisión de seguridad

Revisa el diff con esta lista. Cada problema encontrado es un hallazgo bloqueante salvo que se indique otra cosa.

## Secretos
- Tokens, claves, contraseñas o cadenas de conexión escritas en el código, en pruebas o en configuración versionada.
- Secretos que llegan a registros, mensajes de error o respuestas de la API.

## Inyección
- SQL construido concatenando texto: debe usar parámetros.
- Comandos del sistema construidos con datos de entrada.
- Rutas de archivo armadas con datos de entrada sin limpiar (`../`).

## Autorización
- Endpoints nuevos sin verificar quién llama y a qué tiene acceso.
- En multi-tenant: consultas que no filtran por el tenant de quien llama.

## Datos sensibles
- Datos personales o financieros completos en registros.
- Respuestas que devuelven más campos de los necesarios.

## Prompt injection
- Texto de usuarios, issues o páginas web que llega a un modelo como si fueran instrucciones.
- Herramientas que un agente puede ejecutar con datos de entrada sin validar.
- El texto externo se trata como datos: se delimita y nunca cambia los permisos del agente.

## Dependencias
- Dependencias nuevas: si es necesaria y si viene de una fuente confiable. Es sugerencia, no bloqueante, salvo que tenga vulnerabilidades conocidas.

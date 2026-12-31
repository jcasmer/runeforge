---
name: postgres-migrations
description: Migraciones de PostgreSQL seguras - solo hacia adelante, esquema por tenant y cambios sin bloquear producción. Úsala al crear o modificar tablas, índices o datos con migraciones.
---

# Migraciones de PostgreSQL

## Reglas
- Solo hacia adelante: no se escriben migraciones `down`. Para revertir, se escribe una migración nueva.
- Una migración ya aplicada nunca se edita.
- Cada migración hace un cambio coherente y tiene un nombre que lo describe.
- Las migraciones se ejecutan con un comando aparte, no al arrancar el servidor.

## Cambios sin romper producción
- Agregar una columna obligatoria en tres pasos: agregarla como opcional, rellenar los datos, luego volverla obligatoria.
- Renombrar es agregar la nueva, copiar, migrar el código y eliminar la vieja en otra migración.
- Índices sobre tablas grandes con `CREATE INDEX CONCURRENTLY`, fuera de una transacción.
- Nada destructivo (`DROP`, `TRUNCATE`, borrar datos) sin un plan explícito en la arquitectura.

## Multi-tenant con esquema por tenant
- Los datos compartidos (catálogos, usuarios, configuración) van en el esquema común.
- Los datos de cada cliente van en su propio esquema (`tenant_<id>`).
- Una migración de tenant se aplica a todos los esquemas de tenant y se prueba contra al menos dos.

## Integridad
- Restricciones en la base de datos (`NOT NULL`, `CHECK`, claves foráneas), no solo en el código.
- Montos con `NUMERIC`, nunca con `FLOAT`.

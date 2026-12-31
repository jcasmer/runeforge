---
name: vue-quasar
description: Frontend con Vue 3 y Quasar - componentes con Composition API, composables, estado y llamadas a la API. Úsala al crear o modificar páginas y componentes del frontend.
---

# Frontend con Vue 3 y Quasar

## Componentes
- `<script setup lang="ts">` con Composition API.
- Un componente hace una cosa; si pasa de unas 200 líneas, extrae partes.
- Props tipadas con `defineProps` y eventos con `defineEmits`. Los props no se mutan.
- Usa los componentes de Quasar (`q-table`, `q-form`, `q-input`, `q-dialog`) antes de crear propios.

## Lógica y estado
- La lógica reutilizable va en composables (`useXxx`) en `src/composables/`.
- El estado compartido entre páginas va en un store (Pinia); el local, en `ref` o `reactive` del componente.
- Las llamadas a la API van en un módulo de servicios, nunca dentro de los componentes.

## Formularios y errores
- Valida con las reglas de `q-input` y repite la validación en el backend.
- Muestra los errores de la API con `Notify` de Quasar, con un mensaje que la persona entienda.
- Estados de carga visibles en toda acción que tarde.

## Accesibilidad e idioma
- Etiquetas en todos los campos y textos alternativos en las imágenes.
- Los textos visibles van en archivos de i18n, no escritos en el componente.

## Pruebas
- Lógica de composables con Vitest.
- Componentes con Vue Test Utils, probando lo que ve y hace la persona.

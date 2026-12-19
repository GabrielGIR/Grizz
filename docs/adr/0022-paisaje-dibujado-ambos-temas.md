---
status: aceptada
date: 2026-12-15
---

# Paisaje dibujado también en el tema claro, y transición entre temas

Modifica [ADR-0021](0021-bosque-dibujado-tema-oscuro.md), que dejaba las fotos en el tema claro.

## Contexto y planteo del problema

El bosque dibujado del tema oscuro le gustó al usuario, y pidió lo mismo para el claro, que todavía usaba fotos de nieve y hielo. También pidió una transición corta al cambiar de tema, y sugirió buscarla en Motion.

## Opciones consideradas

**Transición**

1. **`animateView` de Motion** (ya instalado).
2. **View Transitions API del navegador** (`document.startViewTransition`).

`animateView` usa esa misma API por dentro y suma control por elemento, que no hace falta para un fundido de toda la página.

## Decisión

**Paisaje del oso polar** en `src/components/Forest.tsx`: picos de hielo dentados, más bajos y suaves hacia adelante, hasta un banco de nieve; bruma blanca entre las capas y un sol. Usa las mismas profundidades que el bosque, así que el parallax es el mismo.

- **Render:** los dos paisajes se prerenderizan, y el CSS muestra el de `<html data-tema>`. Así la página es correcta antes de que corra React.
- **Fotos:** la página deja de usarlas. Los archivos de `public/fotos/` quedan en el repo por si se quiere volver atrás.

**Transición:** opción 2, en `src/theme.ts`. Es un fundido de 0,5 s de toda la página, definido en `::view-transition-old/new(root)`. Sin soporte del navegador, o con movimiento reducido, el cambio es instantáneo.

### Consecuencias

- 👍 Ningún tema descarga fotos, y `useTema` ya no necesita saber si el tema fue elegido o es el del sistema.
- 👎 El HTML prerenderizado pasa de 96 kB a 107 kB, porque lleva los dos paisajes.
- 👎 Durante el fundido, la bruma y el parallax quedan quietos (el navegador anima dos capturas de pantalla).

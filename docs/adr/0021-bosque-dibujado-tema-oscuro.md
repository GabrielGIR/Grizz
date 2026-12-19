---
status: modificada por ADR-0022
date: 2026-12-15
---

# Bosque dibujado en el tema oscuro, en lugar de fotos

Modifica [ADR-0020](0020-prerender-landing.md) en lo que dice de las fotos de cada tema.

## Contexto y planteo del problema

En tema oscuro, el hero y el cierre mostraban fotos de bosque y niebla de Unsplash, pasadas a gris y oscurecidas. Al usuario no le gustaron. Pidió algo que no fuera una foto y tomó como referencia el paisaje de everswap.com, que es una escena 3D en WebGL con texturas pintadas a mano. En tema claro, las fotos de nieve y hielo sí le gustan.

## Opciones consideradas

1. **Escena 3D en WebGL, como Everswap.** Necesita un motor 3D y arte pintado a medida, y pesa mucho más que una foto.
2. **Bosque dibujado en SVG por código** y animado con Motion, que ya está instalado.
3. **Agregar anime.js.** Duplica lo que ya hace Motion.

## Decisión

Opción 2, en `src/components/Forest.tsx`:

- **Dibujo:** cuatro laderas de pinos generadas con una semilla fija, tres bandas de niebla y una luna, en grises.
- **Movimiento:** al scrollear, cada ladera se queda atrás según su distancia. La niebla deriva sola.

Las fotos de claro quedan como estaban.

### Consecuencias

- **Descargas:** en tema oscuro no se descarga ninguna foto. Una `<source>` con una imagen vacía reemplaza la foto de claro.
- **Peso del HTML:** el bosque va prerenderizado y lleva el HTML de 27 kB a 96 kB (36 kB comprimido). Es menos que la foto que reemplaza.
- **Rendimiento:** cada ladera es su propia capa del compositor, así que el scroll no vuelve a pintar el dibujo. Solo se repintan las bandas de niebla.
- **Inspector de taste-skill:** en tema oscuro avisa que no hay fotos reales. El aviso es esperado.

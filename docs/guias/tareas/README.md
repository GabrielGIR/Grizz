# Tus tareas, paso a paso

Una guía por cada tarea tuya del [plan de trabajo](../../plan-de-trabajo.md). Hacelas en orden.

> **Hacelas en la rama `main-skaodj`**, donde siguen esperándote con su test. En `mvp` ya están resueltas: te sirve para comparar **después** de haberlo intentado, no antes.

| # | Tarea | Qué aprendés | Necesita |
|---|-------|--------------|----------|
| 1 | [`GET /healthz`](01-healthz.md) | Handlers y rutas | Go |
| 2 | [Ejercicio de RLS](02-ejercicio-rls.md) | SQL, roles y políticas | Docker |
| 3 | [Migración de `sucursales`](03-migracion-sucursales.md) | Tablas, claves y permisos | La 2 |
| 4 | [Test de aislamiento](04-test-aislamiento.md) | Tests en Go | La 3 |
| 5 | [Middleware de `request_id`](05-middleware-request-id.md) | Middlewares y contexto | La 1 |
| 6 | [Control de formato en el CI](06-formato-en-ci.md) | GitHub Actions | — |

Para entender el código que te rodea: [guía del esqueleto](../esqueleto.md).

## Antes de la primera

1. Instalá [Go](https://go.dev/dl/) y [Docker Desktop](https://www.docker.com/products/docker-desktop/). Si tu Go es más viejo que el del proyecto, se baja solo el que hace falta.
2. Traé lo último: `git pull` en la rama `main-skaodj`.
3. Entrá a la carpeta: `cd api`. **Todos los comandos de Go se corren desde ahí.**

Si `gofmt -l .` te lista archivos que no tocaste, corré `gofmt -w .` una vez: son los saltos de línea de Windows, y git no los va a tomar como cambios.

## Cómo entregar

```bash
gofmt -w .
git add -A
git commit -m "GET /healthz"
git push
```

Después avisame. Reviso y te digo qué mejorar, sin reescribírtelo. Cuando está bien, le saco el prefijo `TestTarea` a tu test: desde ahí es obligatorio en el CI.

## Si te trabás

1. Leé el error **entero**: casi siempre dice el archivo y la línea.
2. Buscá en el proyecto algo parecido que ya funcione y comparalo.
3. Si pasaron 30 minutos, preguntame. Contame qué esperabas, qué pasó y qué probaste.

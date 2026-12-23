# Tarea 5: middleware de `request_id`

Cuando a alguien le falla algo, te va a mandar una captura. Con el ID que aparece ahí, encontrás en el log exactamente qué pasó.

**Dónde**: `api/internal/plataforma/web/id_peticion.go`. La función ya existe y ya está conectada, pero no hace nada: devuelve `siguiente` tal cual.

## Qué tiene que hacer

Por cada request:

1. Generar un ID nuevo.
2. Mandarlo en la respuesta, en la cabecera `X-Request-Id`.
3. Guardarlo en el contexto, para que lo lean el log y los errores.
4. Pasarle el request al siguiente.

## Pistas

1. Un middleware recibe un handler y devuelve **otro** que lo envuelve. Mirá `LimitarCuerpo`, en `middlewares.go`: es el más corto y tiene la misma forma.
2. Para el ID, `uuid.NewString()`, de `github.com/google/uuid`.
3. Las cabeceras se escriben con `w.Header().Set(...)`, y **antes** de llamar al siguiente: cuando la respuesta empezó a salir, ya es tarde.
4. `peticion.ConID(ctx, id)` devuelve un contexto **nuevo**; no cambia el que le pasás. Lo mismo `r.WithContext(ctx)`: devuelve otro request.
5. No uses un ID que mande el cliente: podría repetirlo o escribir cualquier cosa en tus logs.

## Qué leer

- [Go by Example: Context](https://gobyexample.com/context).
- La [guía del esqueleto](../esqueleto.md), sección 3.7.

## Cómo comprobarlo

```bash
go test ./internal/plataforma/web -run Tarea5
```

| Si dice | Falta |
|---------|-------|
| `el handler no recibió ningún ID en el contexto` | El paso 3, o le pasaste al siguiente el `r` viejo |
| `cabecera X-Request-Id = ""` | El paso 2, o la escribiste después de llamar al siguiente |
| `dos requests recibieron el mismo ID` | Lo generás una sola vez, afuera de la función de adentro |

Después miralo funcionar. Con `go run ./cmd/api` en una terminal, en otra:

```powershell
curl.exe -i http://localhost:8080/v1/me
```

Sin token da `401`. El mismo ID tiene que estar en tres lugares: la cabecera, el `request_id` de la respuesta y la línea del log. Yo ya dejé el log y los errores leyéndolo: cuando tu parte funcione, aparece solo.

## Para pensar

En `servidor.go`, `IDPeticion` es el **primero** de la lista. ¿Qué se perdería si fuera el último?

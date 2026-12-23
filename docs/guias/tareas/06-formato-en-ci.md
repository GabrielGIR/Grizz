# Tarea 6: control de formato en el CI

El CI corre en GitHub con cada push. Vas a sumarle un control: si alguien sube código Go sin formatear, falla.

**Dónde**: `.github/workflows/api.yml`.

## Qué tiene que hacer

Un trabajo nuevo, `formato`, que falle si `gofmt` encuentra algún archivo mal formateado.

## Pistas

1. Copiá la forma del trabajo `tests`: baja el código, instala Go y corre un comando. Cambiá solo el nombre y el último paso.
2. En YAML, los espacios importan. `formato:` va alineado con `tests:`.
3. `gofmt -l .` **lista** los archivos mal formateados, pero termina bien aunque encuentre alguno. Y el CI solo se fija en si el comando terminó bien.
4. Entonces hay que comprobar que la lista esté vacía. En la terminal de Linux:
   - `$(comando)` se reemplaza por lo que imprime el comando.
   - `test -z "texto"` termina bien solo si el texto está vacío.
5. Si falla, que diga **cuáles** archivos son. Un control que solo dice «mal» hace perder tiempo.

## Qué leer

- [Workflow syntax for GitHub Actions](https://docs.github.com/actions/reference/workflow-syntax-for-github-actions): `jobs`, `steps` y `run`.

## Cómo comprobarlo

1. Subí el cambio y miralo en la pestaña **Actions** del repo: `formato` tiene que estar en verde.
2. Agregá espacios de más en un `.go`, subilo y mirá que quede en rojo, con el nombre del archivo.
3. Arreglalo con `gofmt -w .` y volvé a subirlo.

`tareas-pendientes` aparece en rojo mientras te queden tareas: es lo esperado y no frena nada.

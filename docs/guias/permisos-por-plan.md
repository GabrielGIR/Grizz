# Guía de estudio: permisos por plan (entitlements)

> Cómo decidir qué puede usar cada negocio según su plan, y las alternativas para implementarlo.
> Decisión del proyecto: **mapa de permisos en código** (sección 3.2).

---

## 1. Dos preguntas distintas que se suelen mezclar

| Pregunta | Nombre | Depende de | Ejemplo |
|----------|--------|------------|---------|
| ¿Este **negocio** pagó por esta función? | **Entitlements** (derechos del plan) | Plan y estado de la suscripción | "Exportar a Excel es del plan Pro" |
| ¿Este **usuario** puede hacer esto **en este negocio**? | **Autorización** (permisos por rol) | Rol en `membresias` | "Un empleado no puede anular ventas" |

Una acción se permite solo si **las dos** dicen que sí:

```
puede = plan_permite(negocio, función)  AND  rol_permite(usuario, negocio, acción)
```

Mantenelas separadas en el código: cambian por motivos distintos (el plan, por negocio; el rol, por estructura del equipo) y responden con errores distintos (ver sección 4).

---

## 2. Qué tipos de reglas hay

1. **Funciones on/off**: `exportar_excel`, `alertas_stock`, `ajuste_inflacion`, `actualizar_precios`, `flujo_de_caja`, `integraciones`, `comparacion_periodos`.
2. **Límites y cuotas**: sucursales incluidas, usuarios máximos, importaciones CSV permitidas.
3. **Estado de la suscripción**: `en_prueba` (30 días, con permisos de Pro), `activa`, `vencida` (solo lectura), `baja_pedida`. No se guarda: se calcula con las fechas ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)). **Contratar cualquier plan termina la prueba**: desde ese momento rige el plan pagado. Así, quien contrata Avanzado el día 10 no queda limitado a Pro hasta el día 30. La prueba es **sin tarjeta y una por persona**: el segundo negocio de un mismo dueño arranca sin prueba (RN-27).

**Dos exportaciones distintas**, que no hay que confundir:

| | Exportar mis datos | Exportar a Excel (`exportar_excel`) |
|---|---|---|
| Qué es | CSV crudo de todas las tablas del negocio | Reportes con formato (dashboard, margen, kardex) |
| Plan | **Todos**, siempre, incluso `vencida` | Pro y Avanzado |
| Por qué | El usuario nunca queda rehén de sus datos | Es una función de análisis |

---

## 3. Alternativas de implementación

### 3.1 `if` por plan desperdigados (anti-patrón)

```go
if negocio.Plan == "pro" || negocio.Plan == "avanzado" { ... }
```

- 👎 Agregar un plan obliga a buscar y tocar todos los `if`.
- 👎 El front no puede saber qué mostrar sin duplicar la lógica.
- 👎 Imposible testear la matriz plan × función de forma completa.

Sirve para entender por qué existen las demás opciones.

### 3.2 Mapa en código ✅ (elegida)

Un catálogo único en Go, consultado por una sola función:

```go
package planes

type Funcion string

const (
	ExportarExcel     Funcion = "exportar_excel"
	AlertasStock      Funcion = "alertas_stock"
	AjusteInflacion   Funcion = "ajuste_inflacion"
	ImportarCSV       Funcion = "importar_csv" // la importación del alta es gratis y no pasa por acá
	ActualizarPrecios Funcion = "actualizar_precios"
	FlujoDeCaja       Funcion = "flujo_de_caja"
	Integraciones     Funcion = "integraciones"
	ComparacionPeriodos Funcion = "comparacion_periodos"
)

type Plan struct {
	Funciones           map[Funcion]bool
	SucursalesIncluidas int
	SucursalesExtra     bool // se pueden sumar sucursales pagas (US$4 c/u)
	MaxUsuarios         int  // sin contar al dueño; 0 = sin límite
}

// Valores de docs/negocio/estrategia-precios.md. El margen por producto no tiene
// Funcion: es parte del dashboard en todos los planes.
var catalogo = map[string]Plan{
	"basico": {SucursalesIncluidas: 1, SucursalesExtra: false, MaxUsuarios: 2},
	"pro": {
		Funciones: set(ExportarExcel, AlertasStock, AjusteInflacion, ImportarCSV, ActualizarPrecios),
		SucursalesIncluidas: 1, SucursalesExtra: true, MaxUsuarios: 5,
	},
	"avanzado": {
		Funciones: set(ExportarExcel, AlertasStock, AjusteInflacion, ImportarCSV, ActualizarPrecios,
			FlujoDeCaja, Integraciones, ComparacionPeriodos),
		SucursalesIncluidas: 2, SucursalesExtra: true, MaxUsuarios: 0,
	},
}

// PlanEfectivo aplica la prueba gratis: durante 30 días el negocio tiene permisos de Pro.
// Contratar un plan pone PruebaHasta = ahora, así que un plan pagado nunca queda tapado por la prueba.
func PlanEfectivo(n Negocio, ahora time.Time) string {
	if ahora.Before(n.PruebaHasta) {
		return "pro"
	}
	return n.Plan
}

func Puede(n Negocio, f Funcion, ahora time.Time) bool {
	return catalogo[PlanEfectivo(n, ahora)].Funciones[f]
}
```

- 👍 Simple y tipado: un error de tipeo en `Funcion` no compila.
- 👍 Testeable con una tabla (todas las combinaciones plan × función).
- 👍 Versionado en git: cada cambio de planes queda en un PR.
- 👎 Cambiar un plan requiere un deploy.
- 👎 No permite excepciones por negocio ("a este cliente le regalamos Excel") sin agregar algo más.

**Cuándo migrar**: cuando haya que hacer excepciones por cliente o cambiar planes sin deployar → 3.3.

### 3.3 Tablas en la base de datos

```
planes(id, nombre)
funciones(id, clave)
plan_funciones(plan_id, funcion_id, limite)
negocio_overrides(negocio_id, funcion_id, habilitada, limite, vence_en)
```

- 👍 Excepciones por negocio, promociones con vencimiento, cambios sin deploy.
- 👍 Base para una pantalla de administración.
- 👎 Las claves de función pasan a ser strings no chequeados al compilar.
- 👎 Hay que cachear para no consultar en cada request.

### 3.4 Entitlements del proveedor de cobro

Algunos procesadores de pago modelan los derechos del plan: vos definís "features" asociadas a productos, y el proveedor te dice qué tiene activo cada cliente (por ejemplo, Stripe Entitlements).

- 👍 La fuente de verdad es la suscripción paga: no hay desincronización entre lo cobrado y lo habilitado.
- 👎 Te ata al proveedor; con Mercado Pago (el más probable en Argentina) no está garantizado que exista algo equivalente. **Verificalo antes de depender de esto.**
- 👎 La app depende de un servicio externo para cada chequeo (se necesita caché o webhooks).

### 3.5 Servicio de feature flags

Unleash, LaunchDarkly o Flagsmith, con el estándar **OpenFeature** como interfaz común.

- 👍 Excelentes para **lanzamientos graduales**, experimentos A/B y apagar funciones en caliente.
- 👎 Están pensados para *releases*, no para *billing*: modelar planes ahí mezcla dos responsabilidades.
- 👎 Otra dependencia externa más.

Útil **además** del mapa de planes, no en lugar de él (por ejemplo, para habilitar la plantilla de restaurante solo a algunos negocios beta).

### 3.6 Motores de políticas de autorización

- **OPA** (lenguaje Rego), **Cedar** (AWS) y **OpenFGA** (modelo Zanzibar, autorización por relaciones).
- 👍 Políticas complejas declarativas, auditables y testeables por separado del código.
- 👎 Demasiado para tres roles fijos y tres planes.

Conviene conocerlos: si la autorización crece (permisos por sucursal, roles personalizados), este es el camino.

### Comparación

| Opción | Complejidad | Cambios sin deploy | Excepciones por cliente | Momento adecuado |
|--------|-------------|--------------------|--------------------------|------------------|
| `if` desperdigados | Muy baja | No | No | Nunca |
| **Mapa en código** | Baja | No | No | **MVP** |
| Tablas en BD | Media | Sí | Sí | Con clientes y ventas reales |
| Entitlements del proveedor | Media | Sí | Depende | Cobro integrado y proveedor que lo soporte |
| Feature flags | Media | Sí | Sí | Lanzamientos graduales |
| Motor de políticas | Alta | Sí | Sí | Autorización compleja |

---

## 4. Dónde se aplica

- **El backend es la fuente de verdad.** El front solo **refleja** los permisos (candados, botones deshabilitados, "mejorá tu plan"). Cualquier chequeo que exista solo en el front se saltea con una llamada directa a la API.
- **Un solo punto de chequeo** en Go: un middleware por ruta (`RequiereFuncion(planes.ExportarExcel)`) o una llamada explícita al inicio del caso de uso.
- **Códigos HTTP distintos**:
  - `402 Payment Required`: el plan no incluye la función, o la suscripción venció.
  - `403 Forbidden`: el rol del usuario no lo permite.
  Con esto el front sabe si mostrar "mejorá tu plan" o "pedile permiso al dueño".
- **Endpoint `GET /me/permisos`**: devuelve el plan efectivo, las funciones habilitadas, los límites y el uso actual. El front lo carga una vez y arma los candados.

### Límites bajo concurrencia

Contar y después insertar tiene una carrera: dos requests simultáneos ven "1 sucursal de 1" y crean dos. Se resuelve bloqueando la fila del negocio dentro de la transacción:

```sql
SELECT 1 FROM negocios WHERE id = $1 FOR NO KEY UPDATE;  -- serializa altas del mismo negocio
SELECT count(*) FROM sucursales WHERE archivado_en IS NULL;
-- si count < límite → INSERT
```

Es `FOR NO KEY UPDATE` y no `FOR UPDATE` porque cada venta o compra apunta al negocio con una clave foránea, y Postgres toma ahí un `FOR KEY SHARE`. Con `FOR UPDATE`, archivar una sucursal mientras se carga una compra termina en deadlock; con `FOR NO KEY UPDATE` conviven, y dos altas simultáneas igual pasan de a una.

**Usuarios**: el límite **no cuenta al dueño** y se verifica **al aceptar la invitación**, no al crearla ([requisitos](../requisitos/mvp.md), RN-26). Se cuentan las membresías con `negocio_id = $1 AND baja_en IS NULL AND rol <> 'dueno'`, con el mismo bloqueo de la fila del negocio. El filtro por negocio va **siempre** en el SQL: la política de `membresias` también deja ver las membresías del usuario actual en otros negocios, y al aceptar una invitación ese usuario es el invitado ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)). Un Básico es dueño + 2 usuarios.

### Bajar de plan

El dueño elige el plan y, en el mismo pedido, qué sucursales archiva y a qué miembros da de baja (decidido el 21/12/2026, RN-29). Funciona también con la cuenta vencida. Si lo que queda no entra en el plan nuevo, se rechaza (`409`) con la lista de lo que sobra y no cambia nada ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)). Se descarta dejar recursos "congelados": es un estado más que todo el código tendría que contemplar.

### Solo lectura tras la prueba

Un middleware: si la suscripción está `vencida` (o el dueño pidió la baja) y el método no es `GET`, `HEAD` u `OPTIONS` → `402`. Excepciones, solo para el dueño: **exportar los propios datos** (el usuario nunca queda rehén de sus datos), elegir un plan con sus ajustes, revocar invitaciones y pedir o cancelar la baja ([ADR-0023](../adr/0023-estado-suscripcion-y-solo-lectura.md)).

---

## 5. Cómo testearlo

- **Test de tabla** que recorre todas las combinaciones plan × función y compara con una matriz esperada escrita a mano. Si alguien cambia el catálogo sin querer, el test falla.
- Casos de borde de la prueba: el día 29, el día 30 a las 23:59 en la zona horaria del negocio, el día 31; contratar Avanzado durante la prueba da Avanzado, no Pro.
- Bajar de Pro a Básico con 2 sucursales activas → `409`.
- Básico que intenta crear una segunda sucursal → `402` (no admite sucursales extra). Pro con 1 sucursal contratada → `402` "pedí una sucursal extra"; con 2 contratadas → se crea. El número de contratadas lo fija `grizz-admin activar-plan` (RN-33).
- Límite de sucursales con dos requests concurrentes (test de integración).
- Un empleado con plan Pro que intenta anular → `403`; un dueño con plan Básico que intenta exportar a Excel → `402`; el mismo dueño exporta sus datos en CSV → `200`.
- Básico con dueño + 2 usuarios: una tercera invitación se crea, pero aceptarla → `402`.
- Un usuario que ya fue dueño crea un segundo negocio: arranca sin prueba, en solo lectura. Dos altas simultáneas del mismo usuario: solo una tiene prueba.

---

## 6. Bibliografía

- Pete Hodgson en martinfowler.com, [Feature Toggles (aka Feature Flags)](https://martinfowler.com/articles/feature-toggles.html): distingue *release*, *ops*, *experiment* y **permissioning toggles** (lo nuestro).
- OWASP, [Authorization Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html): validar siempre en el servidor, negar por defecto.
- NIST, [Role Based Access Control](https://csrc.nist.gov/projects/role-based-access-control): el modelo RBAC formal.
- NIST SP 800-162, [Guide to Attribute Based Access Control (ABAC)](https://csrc.nist.gov/pubs/sp/800/162/upd2/final).
- Google, [Zanzibar: Google's Consistent, Global Authorization System](https://research.google/pubs/zanzibar-googles-consistent-global-authorization-system/): base de OpenFGA y de la autorización por relaciones.
- Stripe, [Entitlements](https://docs.stripe.com/billing/entitlements): ejemplo de entitlements gestionados por el proveedor de cobro.
- [OpenFeature](https://openfeature.dev/), [Unleash](https://docs.getunleash.io/), [LaunchDarkly](https://docs.launchdarkly.com/).
- [Open Policy Agent](https://www.openpolicyagent.org/docs/latest/), [Cedar](https://www.cedarpolicy.com/), [OpenFGA](https://openfga.dev/).
- MDN, [402 Payment Required](https://developer.mozilla.org/en-US/docs/Web/HTTP/Status/402) y [403 Forbidden](https://developer.mozilla.org/en-US/docs/Web/HTTP/Status/403).

# Estrategia de precios — Grizz — 14/12/2026

> **Estado: adoptada el 14/12/2026.** Los planes de la sección "Planes propuestos" reemplazan a los de "Estado anterior", que queda como registro de lo anterior.
>
> Revisión de los planes definidos en la entrevista de diseño, hecha con la skill `pricing-strategy`.
> Los supuestos sin confirmar están marcados *(supuesto, confirmar)* y se listan al final.

---

## Estado anterior (reemplazado)

Lo que se había definido en la entrevista:

| Plan | Precio | Incluye |
|------|--------|---------|
| Básico | US$5/mes | Inventario, compras, ventas, gastos, dashboard mensual nominal, 1 sucursal, 1 usuario, CSV del alta |
| Pro | US$12/mes | + rentabilidad por producto, alertas de stock, inflación/USD, exportar a Excel, multiusuario, más importaciones CSV, actualización automática de precios |
| Avanzado | US$25/mes | + flujo de caja, integraciones (Mercado Pago, Tiendanube), comparación entre períodos |
| Sucursal extra | US$3/mes | — |

Además: precio fijado en USD y cobrado en ARS al dólar oficial, prueba de Pro por 14 días sin tarjeta y después solo lectura, cobro real diferido.

**Problema a resolver**: validar que la estructura tenga sentido frente al mercado argentino antes de construir la parte de planes (paso 8 del MVP).

---

## Contexto competitivo (Argentina, diciembre 2026)

Precios relevados en comparativas de octubre a diciembre de 2026, convertidos a dólar oficial ≈ $1.650 *(supuesto, confirmar)*. **Verificar en cada sitio antes de usarlos**: los relevamientos de terceros se desactualizan rápido.

| Competidor | Plan de entrada con stock | ≈ USD/mes | Lidera con |
|------------|---------------------------|-----------|------------|
| Alegra POS | Emprendedor $19.999 + IVA (2 usuarios, 1 depósito, factura electrónica) | ~12 + IVA | Precio bajo, punto de venta, facturación |
| Stock Web | Emprendedor $36.000 (500 productos, 1 usuario) | ~22 | Stock simple |
| Dux Software | Inicial desde $36.000 + IVA | ~22 + IVA | Gestión comercial |
| Tilo | $49.000 final (stock, ML, Tiendanube) | ~30 | Integración con canales online |
| Gestión Ágil | $50.000 (30 días gratis) | ~30 | Enfocado en emprendedores |
| Xubio | Emprendedor Ilimitado $124.600 + IVA (gratis sin stock) | ~75 + IVA | Contable y facturación, plan gratis |
| Contabilium | Standard $122.000 + IVA (10 días de prueba) | ~74 + IVA | ERP con contabilidad |

**Lectura del mercado**:

1. **Todos venden facturación electrónica de ARCA como núcleo.** Grizz no la tiene en el MVP. Para muchos monotributistas, "sistema de gestión" significa "con qué facturo". Grizz no puede competir de frente: se posiciona como **análisis**, no como facturador.
2. **Nadie lidera con "cuánto ganaste de verdad este mes".** Los competidores dan reportes, pero su mensaje es facturar y controlar stock. Ahí está el espacio de Grizz: ganancia real, margen por producto y ajuste por inflación.
3. **Casi todos publican "+ IVA".** Un emprendedor monotributista no recupera IVA, así que para él el precio real es 21% más alto que el publicado.

---

## Modelo recomendado

**Planes escalonados (good-better-best) + cargo por sucursal.**

Aplicando el árbol de decisión de la skill:

1. ¿El valor escala con algo que el cliente puede prever? **Sí: las sucursales.** Más sucursales = más operación = más valor, y el cliente sabe cuántas tiene. → El cargo por sucursal se mantiene.
2. ¿El valor se concentra en funciones identificables? **Sí: inflación, precios automáticos e integraciones.** → Planes escalonados.
3. **No cobrar por usuario**: castiga la adopción y empuja a compartir la contraseña (el dueño y el empleado usan la misma cuenta, y se pierde el "quién anuló esta venta").

**Unidad de valor**: la **sucursal activa**.

---

## Planes propuestos

| | **Básico** | **Pro** | **Avanzado** |
|---|---|---|---|
| **Para quién** | Emprendimiento de 1–2 personas, un punto de venta | Negocio que ya tiene empleado o vende mucho y necesita reaccionar a la inflación | Negocio que vende online y en local, o con varias sucursales |
| **Precio mensual** | **US$6** | **US$15** | **US$29** |
| **Precio anual** (2 meses gratis, ≈17%) | US$60 | US$150 | US$290 |
| **Sucursales incluidas** | 1 | 1 | 2 |
| **Sucursal extra** | — | US$4 | US$4 |
| **Usuarios** (sin contar al dueño) | 2 | 5 | Sin límite |
| **Funciones** | Inventario con variantes, compras, ventas, gastos, comprobante, dashboard mensual con **ganancia y margen por producto** | + ajuste por inflación y USD, **actualización automática de precios**, alertas de stock, exportar a Excel, importaciones CSV | + flujo de caja proyectado, integraciones Mercado Pago y Tiendanube, comparación entre períodos |
| **Barrera que justifica subir** | — | **Inflación**: ver la ganancia real y repreciar sin hacerlo producto por producto | **Canales y escala**: sincronizar ventas online y manejar varias sucursales |

Los precios se publican **finales**, sin "+ IVA" *(supuesto: depende de tu condición fiscal, confirmar)*.

### Cambios respecto de lo definido, y por qué

| Cambio | Antes | Ahora | Motivo |
|--------|-------|-------|--------|
| Margen por producto | Pro | **Básico** | Es la promesa central ("análisis financiero"). Sin margen, el Básico es una planilla de stock y parece una demo. El dato ya se calcula (costo ponderado), así que no cuesta nada mostrarlo. |
| Prueba gratis | 14 días | **30 días** | El valor del producto es "cómo te fue en el mes". Con 14 días, el usuario nunca ve un cierre de mes completo antes de tener que pagar. |
| Usuarios en Básico | 1 | **2** | Muchos emprendimientos tienen dos socios. Con 1 usuario comparten la cuenta, y además Alegra incluye 2 en su plan de entrada. **Actualizado el 15/12/2026**: hay un solo dueño por negocio, que no cuenta; los socios comparten la cuenta del dueño ([requisitos](../requisitos/mvp.md#2-roles)). |
| Sucursales en Avanzado | 1 | **2** | El cliente de Avanzado es el que más probablemente tenga una segunda sucursal: si viene incluida, el salto de plan se siente natural. |
| Precios | 5 / 12 / 25 (+3) | 6 / 15 / 29 (+4) | Siguen muy por debajo del mercado, pero lejos del límite donde "barato" se lee como "poco serio". |
| Plan anual | No había | 2 meses gratis | En Argentina, pagar el año por adelantado en pesos protege al cliente de la devaluación: es un argumento de venta real. Para vos mejora la caja y reduce la baja. |

### Posicionamiento: **precio bajo (value), con una advertencia**

- El Básico cuesta la mitad que el plan de entrada más barato con stock (Alegra) y no tiene "+ IVA".
- Se justifica porque **no incluye facturación electrónica**: no es más barato por lo mismo, es más barato por otra cosa.
- La advertencia de la skill ("precio bajo sin unidad económica sólida es peligroso") no aplica de la misma forma acá: el costo marginal por cliente es ≈ $0 (Lambda + Neon). El costo real es el **soporte**, y se mitiga con la cuenta de demostración y la guía de alta.

---

## Disparador de paso a pago

No hay plan gratis (ver la evaluación de freemium más abajo). El paso a pago lo dispara el **cierre del primer mes**:

1. **Días 1 a 30**: prueba con todo lo de Pro.
2. **Día 30**: el dashboard muestra el primer mes completo, con ganancia real y margen por producto. Es el momento de mayor valor percibido.
3. **Día 31**: la cuenta pasa a **solo lectura**. El usuario puede ver su dashboard y exportar sus datos, pero no cargar ventas nuevas.

Disparador Básico → Pro: el **primer mes con inflación visible**, cuando el dashboard en pesos nominales dice "vendiste 8% más" y el aviso dice "la inflación del mes fue 3%: mirá tu crecimiento real en Pro".

### ¿Freemium? No

| Criterio | ¿Se cumple? |
|----------|-------------|
| Costo marginal por usuario gratis ≈ 0 | ✅ Infraestructura sí; soporte no |
| Producto viral (efecto de red, compartir) | ❌ Cada negocio usa Grizz solo |
| El plan gratis da valor real | ⚠️ Habría que regalar el núcleo (stock + dashboard) |
| Disparador claro para pagar | ✅ Inflación, sucursales |
| Conversión realista (2–5%) | ❌ Con un solo desarrollador, el 95% que no paga es puro costo de soporte |

**Alternativa para el portfolio**: una **cuenta de demostración pública** con datos ficticios precargados (un negocio de ropa con 6 meses de historia), sin registrarse. Muestra el producto a reclutadores y a posibles clientes sin abrir un plan gratis. **Fuera del MVP** (decidido el 15/12/2026).

---

## Implementación del cobro (para cuando llegue)

**En el MVP el cobro es manual** (decidido el 15/12/2026): el dueño elige un plan, paga por transferencia o con un link de pago de Mercado Pago, y el plan se activa con un comando de administración ([requisitos](../requisitos/mvp.md), CU-22). Lo que sigue aplica a las suscripciones automáticas.

- Precio base en USD. El monto en ARS se calcula **una vez por período** con el dólar oficial del día de facturación (`dolarapi.com` o BCRA), y se muestra en pesos con la leyenda "se actualiza mensualmente según dólar oficial".
- **Tope de aumento**: si el dólar oficial sube más de 15% en un mes, el aumento al cliente se limita a 15% y la diferencia se absorbe *(supuesto, confirmar)*. Una devaluación brusca no debería generar bajas masivas.
- Mercado Pago (suscripciones) cobra un monto fijo: el monto se actualiza por API antes de cada período. Considerá su comisión en el precio neto.

---

## Lanzamiento y cambios de precio

- **Precio de fundador**: los primeros 50 clientes pagos mantienen su precio en USD por 12 meses. Recompensa a los primeros usuarios y genera urgencia.
- **Respeto de precios anteriores (*grandfathering*)**: **sí**, para cualquier cambio futuro de precios en USD. Los clientes existentes mantienen el precio 6 meses y se les avisa con 30 días de anticipación. El ajuste mensual en pesos **no** es un cambio de precio: se comunica desde el registro.
- **Comunicación**: email y banner en la app 30 días antes. Nunca un cambio sorpresa en el resumen de cobro.
- **Vuelta atrás**: si la conversión de prueba a pago baja más de 30% durante dos meses después de un cambio, se vuelve al precio anterior para los registros nuevos.

---

## Riesgos

| Riesgo | Mitigación |
|--------|------------|
| Sin facturación electrónica, muchos prospectos descartan Grizz de entrada | Mensaje claro: "Grizz no reemplaza tu facturador, te dice cuánto ganás". Agregar facturación de ARCA en un plan superior cuando haya demanda medida (contar cuántos la piden). |
| Precio bajo + mucho soporte = trabajo sin ingreso | Guía de alta, cuenta de demostración, preguntas frecuentes. Soporte solo por email en Básico. |
| Devaluación brusca → salto en pesos → bajas | Tope mensual de aumento; plan anual como cobertura. |
| Los usuarios comparten la contraseña | 2 usuarios incluidos desde el Básico, sin contar al dueño; registro de quién hizo cada cosa visible para el dueño. **Excepción aceptada**: los socios comparten la cuenta del dueño (un solo dueño por negocio), así que entre ellos no se distingue quién hizo qué. |
| El plan intermedio se come todo (Pro alcanza para siempre) | La barrera de Avanzado son **necesidades** (canales online, sucursales), no detalles. |
| Competidores agregan "ganancia real" a sus reportes | Velocidad: el foco de Grizz es el análisis; el de ellos, la facturación. |

---

## Métricas a seguir

| Métrica | Objetivo inicial *(supuesto)* |
|---------|------------------------------|
| **Activación**: % de pruebas que cargan ≥ 10 ventas en la primera semana | > 40% |
| Conversión de prueba a pago | > 15% (prueba sin tarjeta) |
| Baja mensual por plan | < 5% |
| ARPU (ingreso promedio por cliente) | > US$9 |
| Ingreso por expansión (sucursales extra + subidas de plan) | > 10% del ingreso total |

**Contra-métricas** (para detectar incentivos perversos):

- **Sesiones simultáneas por usuario**: si sube, se comparten contraseñas y el límite de usuarios está mal puesto. Medirla en encargados y empleados: en la cuenta del dueño es esperable (socios).
- **Exportaciones durante el modo solo lectura**: si son muchas, el usuario se va con sus datos y el disparador de pago no está funcionando.
- **Tickets de soporte por cliente pago**: si crece más que el ingreso, el precio no cubre el costo real.
- **Motivo de baja**: si "le falta facturación" es el primero, es la próxima función a construir.

---

## Supuestos a confirmar

1. Dólar oficial ≈ $1.650 para la comparación (diciembre 2026).
2. Precios de la competencia tomados de comparativas de terceros (octubre a diciembre 2026), no de los sitios oficiales.
3. Precios publicados finales: depende de tu condición fiscal (monotributo o responsable inscripto).
4. Tope de aumento mensual del 15%.
5. Objetivos de las métricas: puntos de partida, ajustar con datos reales.
6. Comisión de Mercado Pago no incluida en el análisis.

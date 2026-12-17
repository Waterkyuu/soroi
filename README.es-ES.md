<div align="center">
  <img src="./assets/soroi-ribbon.png" alt="Soroi" width="160" />

  <h1>Soroi</h1>
  <p lang="ja"><em>揃い（そろい）</em></p>

  <p><strong>Gestiona consultas, deduplicación de solicitudes, lecturas y escrituras en caché, reintentos y procesamiento automático por lotes</strong></p>
  <p>Un cliente de consultas con seguridad de tipos y sin dependencias externas para Go 1.22 o posterior</p>
  <p>Comparte datos entre componentes, agrupa solicitudes duplicadas y observa el estado de las consultas.</p>

  <p>
    <a href="https://waterkyuu.github.io/soroi/"><img src="https://img.shields.io/badge/Docs-soroi-ff8c1a.svg" alt="Docs"/></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"/></a>
    <a href="https://pkg.go.dev/github.com/Waterkyuu/soroi"><img src="https://pkg.go.dev/badge/github.com/Waterkyuu/soroi.svg" alt="Go Reference"/></a>
  </p>
  <p><a href="./README.md">English</a> · <a href="./README.zh-CN.md">简体中文</a> · <a href="./README.ja-JP.md">日本語</a> · <a href="./README.ko-KR.md">한국어</a> · <strong>Español</strong> · <a href="./README.fr-FR.md">Français</a></p>
  <p><a href="#funciones">Funciones</a> · <a href="#instalación">Instalación</a></p>
</div>

![Consola de pruebas de rendimiento](./assets/soroi-benchmark-console.gif)

## Instalación

```sh
go get github.com/Waterkyuu/soroi
```

## ¿Por qué usar soroi?

Si te gustan la gestión del estado de las consultas de tanstack query, la deduplicación de solicitudes de singleflight, la caché en memoria de otter, las cargas por lotes de dataloader, las esperas progresivas de retry-go o el control de concurrencia de semaphore, te gustará soroi ❤️.

Es una biblioteca de consultas todo en uno para Go, rápida, potente y ligera. Te ofrece herramientas para gestionar consultas, reintentar solicitudes fallidas, agrupar solicitudes duplicadas, consultar datos periódicamente y actualizarlos de forma automática.

| Biblioteca | Función principal | Cómo lo hace soroi |
| --- | --- | --- |
| tanstack query | Gestiona consultas, mutaciones y actualizaciones en segundo plano | `Query` comparte el estado y `Mutation` puede actualizar consultas relacionadas después de escribir. |
| singleflight | Agrupa llamadas simultáneas con la misma clave | `Fetch` y `Query` comparten una carga en curso para la misma clave. |
| otter v2 | Carga, actualiza y caduca datos en caché | `StaleTime` controla la vigencia, `MaxAge` limita la antigüedad y `GCTime` elimina entradas inactivas. |
| ristretto | Gestiona la admisión y expulsión según un presupuesto de coste | `MaxEntries` limita el número de entradas con expulsión LRU. |
| dataloader | Agrupa consultas por clave en una sola petición | `Batcher` agrupa claves distintas y `LoadMany` devuelve los resultados en el orden original. |
| gocache | Encadena varios almacenes de caché | `SharedStore` combina la caché local con un almacén compartido como Redis. |
| retry-go | Reintenta operaciones con esperas progresivas | `RetryIf` elige los errores y `RetryDelay` controla la espera. |
| semaphore | Limita el acceso simultáneo a un recurso | `Executor` limita las tareas activas y en cola. |

Cuando varias personas abren el mismo enlace a un producto, el servidor Go agrupa las consultas por SKU y lee el catálogo una sola vez. Las siguientes visitas reutilizan la descripción y las especificaciones en caché.

### Rendimiento

Las [pruebas de v0.4.0](https://github.com/Waterkyuu/soroi/releases/tag/v0.4.0) usaron 8 workers y la política de caché predeterminada. Se midieron por separado las lecturas y las sobrescrituras de valores ya almacenados en caché.

| Operación | 1 clave compartida | 1024 claves |
| --- | ---: | ---: |
| Lectura (`Get`) | **3.561 ns/op** (280.82 M ops/s) | **5.8815 ns/op** (170.02 M ops/s) |
| Sobrescritura (`Set`) | **203.55 ns/op** (4.91 M ops/s) | **42.56 ns/op** (23.50 M ops/s) |

<sub>Apple M3 Pro · Go 1.27.1 · Mediana de cuatro ejecuciones de 300 ms. Las tasas indican el rendimiento total de los 8 workers.</sub>

## Funciones

### Consultas y suscripciones

- [Consultas tipadas compartidas](./docs/queries.en-US.md) — Un cliente gestiona varios tipos de resultado. Las solicitudes simultáneas con la misma clave comparten la carga y cada llamada puede cancelar la espera mediante `context`.
- [Estado de la consulta](./docs/queries.en-US.md) — Consulta `Snapshot()` o recibe cambios de carga, actualización y errores mediante `Updates()`. Si falla la actualización, los datos disponibles se conservan.
- [Suscripciones múltiples](./docs/queries.en-US.md) — `Queries` mantiene el orden de entrada y `QueriesWithCombine` combina los estados en un resultado con el tipo que elijas.
- [Sondeo periódico](./docs/query-options.en-US.md#subscription-polling) — Cada clave usa el menor `RefetchInterval` positivo entre sus suscripciones activas. Si hay una carga en curso, se omite el ciclo. El sondeo termina al salir el último suscriptor con sondeo activo.
- [Consultas infinitas](./docs/infinite-queries.en-US.md) — `InfiniteQuery` añade páginas por cursor y actualiza la secuencia cargada. Si falla, conserva las páginas existentes.
- [Definiciones reutilizables](./docs/query-options.en-US.md) — Comparte claves, funciones y opciones con `QueryDefinition`. Controla la carga automática con `Disable` y `SetEnabled`.
- [Reintentos y tiempos de espera](./docs/query-options.en-US.md) — `QueryOptions` configura las condiciones de reintento, los intervalos de espera y el tiempo límite por consumidor.
- [Procesamiento por lotes](./docs/batching.en-US.md) — `Batcher` agrupa solicitudes de claves distintas. `LoadMany` recibe una lista de claves y devuelve los resultados en el orden original.

### Caché y sincronización

- [Lectura y precarga](./docs/cache.en-US.md) — `Fetch` espera datos vigentes, `Prefetch` los carga por adelantado y `FetchWithExpiry` conserva una fecha de caducidad absoluta.
- [Acceso a la caché](./docs/cache.en-US.md) — `Get` lee el valor almacenado, `GetState` devuelve el estado completo y `Set` publica el nuevo valor.
- [Capacidad y ciclo de vida](./docs/cache.en-US.md) — `MaxEntries` limita las entradas con expulsión LRU. `StaleTime` controla la vigencia, `MaxAge` la antigüedad máxima y `GCTime` la eliminación del estado inactivo.
- [Actualizaciones atómicas](./docs/updates.en-US.md) — `Update` transforma el valor almacenado. Si hay cambios simultáneos, devuelve `ErrUpdateConflict` y conserva el resultado más reciente.
- [Mutaciones](./docs/mutations.en-US.md) — `Mutation` permite seguir la escritura, sincronizar la caché y esperar las actualizaciones relacionadas. Los errores de escritura y sincronización se comunican por separado.
- [Invalidación y actualización](./docs/invalidation.en-US.md) — `Invalidate` marca los datos como obsoletos y actualiza las consultas con suscripciones activas. `InvalidateAndWait` espera el resultado de cada clave.
- [Etiquetas](./docs/query-tags.en-US.md) — Relaciona detalles, listas y totales con una etiqueta para actualizarlos juntos y mantener independientes sus entradas de caché.
- [Filtros](./docs/query-filters.en-US.md) — `QueryFilter` selecciona por clave, etiqueta o predicado para invalidar, esperar actualizaciones, cancelar cargas o eliminar resultados.
- [Caché compartida](./docs/shared-cache.en-US.md) — El adaptador de Redis admite reutilización entre procesos, códecs, escrituras condicionales y lectura desde el origen si falla la caché.
- [Invalidación entre instancias](./docs/shared-invalidation.en-US.md) — Invalida claves o etiquetas remotas. Las demás instancias reciben avisos con `WatchShared` y actualizan sus consultas locales.

### Concurrencia y observabilidad

- [Límites de ejecución](./docs/execution.en-US.md) — Las consultas, mutaciones y lotes pueden compartir un `Executor`. `MaxConcurrent` limita el trabajo activo y `MaxQueued` la cola FIFO. El exceso devuelve `ErrQueueFull`.
- [Observabilidad](./docs/observability.en-US.md) — `client.Stats()` informa de aciertos de caché, solicitudes agrupadas, tiempos de carga, fallos, reintentos y limpiezas.
- [Eventos de diagnóstico](./docs/events.en-US.md) — `SubscribeEvents` permite rastrear por clave el motivo y el origen de una carga, las solicitudes agrupadas y los resultados descartados.

## Primeros pasos

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Waterkyuu/soroi"
)

// main shares one client across two queries with different result types.
func main() {
	ctx := context.Background()
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()

	loadName := func(context.Context) (string, error) {
		fmt.Println("loading name")
		return "Retro", nil
	}
	loadStock := func(context.Context) (int, error) {
		fmt.Println("loading stock")
		return 10, nil
	}

	for range 2 {
		name, err := soroi.Fetch(ctx, client, "retro:name", loadName)
		if err != nil {
			log.Fatal(err)
		}
		stock, err := soroi.Fetch(ctx, client, "retro:stock", loadStock)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s · %d in stock\n", name, stock)
	}
}
```

```text
loading name
loading stock
Retro · 10 in stock
Retro · 10 in stock
```

El mismo cliente maneja resultados `string` e `int`. Cada clave tiene su propio tipo, que `Fetch` deduce de la función de carga. En la segunda vuelta, ambas lecturas se resuelven desde la caché.

## ¿Dónde puedes usar soroi? ¡En cualquier parte!

Todos los ejemplos siguientes están en el directorio [`examples`](./examples/).

### Aplicaciones de escritorio

<sub>Esta aplicación de escritorio está desarrollada con MyGo v1.0.0-beta.10.</sub>

#### Paginación con caché

Cada página tiene una clave propia, como `projects/page/1`. Abrir las páginas 1 y 2 genera dos solicitudes al origen. Al volver a la primera página o abrir de nuevo la lista, `Snapshot()` muestra las filas al instante y **Source requests** se mantiene en **2**.

![Paginación con caché](./assets/soroi-mygo-cache.gif)

#### Actualización automática por etiqueta

El detalle del proyecto y el recuento de revisiones pendientes usan claves distintas y comparten la etiqueta `project:northstar`. **Approve project** invalida esa etiqueta una sola vez. Ambas tarjetas conservan sus datos durante la actualización. El estado cambia a **Approved** y los pendientes bajan de **1 a 0**.

![Actualización automática por etiqueta](./assets/soroi-mygo-auto-refresh.gif)

#### Deduplicación entre vistas

El resumen, el selector de proyectos y la vista previa se suscriben a `projects/page/1`. La primera vista inicia la solicitud y las otras dos se suman. Las tres reciben el mismo resultado y `client.Stats()` registra **2 solicitudes agrupadas y 1 carga**.

![Deduplicación entre vistas](./assets/soroi-mygo-request-merging.gif)

### Móvil

<sub>Vista previa móvil de Fyne v2.8.3 · Horarios de ejemplo</sub>

Consulta los trenes de Fujisawa a Kamakura en [Kumo Rail](./examples/mobile/). Al llegar al final de la lista, `soroi.InfiniteQuery` carga las cinco salidas siguientes. Guarda el tren de las **09:00** y vuelve a la lista. Verás la estrella azul y podrás continuar donde lo dejaste sin volver a cargar los horarios.

<img src="./assets/soroi-mobile.gif" width="380" alt="Carga de más trenes a Kamakura, selección del tren de las 09:00 como favorito y regreso a la misma posición" />

#### Búsqueda de destinos en tiempo real

<sub>Vista previa móvil de Fyne · Búsqueda en tiempo real con Open-Meteo</sub>

En el [selector de destinos](./examples/mobile/search/), la búsqueda pasa de **Kama** a **Kamaku** y luego a **Kamakura**. Al cambiar el texto, `Client.Cancel` canceló las dos primeras solicitudes HTTP ya enviadas. La tercera devolvió **200 OK**. Al repetir **Kamakura**, se usó la caché. [Ver el registro de eventos](./assets/soroi-mobile-search.csv).

<img src="./assets/soroi-mobile-search.gif" width="380" alt="Dos solicitudes canceladas, una respuesta correcta y un acierto de caché" />

### TUI

#### [Monitor de GitHub Actions](./examples/tui/github_action/)

Supervisa seis repositorios de Go y seis de Rust. Al inicio, el `Executor` de soroi ejecuta **3 solicitudes** a la API de GitHub y deja **9 en cola**. Al terminar una, empieza la siguiente. `Queued` baja hasta cero mientras `Active` se mantiene en `3/3`. El inicio se reproduce a un tercio de la velocidad real.

![Tres solicitudes activas a GitHub y nueve en cola en Rex](./assets/soroi-tui-github-action.gif)

#### [Gestor de contenedores Docker](./examples/tui/lazydocker/)

Cambia de contenedor con **↑/↓** y observa `QUERIES`. La suscripción a la lista se mantiene y la de estadísticas pasa de `docs-preview` a `edge-proxy`. Al detener el proxy y volver a iniciarlo, solo `containers` y `stats/edge-proxy` muestran `Refreshed` en las columnas `AFTER STOP` y `AFTER START`.

![Cambio de suscripción y actualización de dos consultas de Docker en Rex](./assets/soroi-tui-lazydocker.gif)

### Servidor web

<sub>Este servidor utiliza el paquete net/http de Go.</sub>

La [API de productos](./examples/server/) comparte las lecturas de cada SKU con `soroi.Fetch`. El `Executor` admite dos consultas simultáneas al catálogo y una en espera. Si la cola está llena, una solicitud para otro SKU sin datos en caché recibe **HTTP 503**. Los aciertos de caché y las solicitudes que se unen a una lectura en curso no ocupan plazas adicionales.

![Consultas de productos, aciertos de caché y límite de concurrencia](./assets/soroi-server.gif)

#### Recomendaciones con GraphQL

Los cuatro productos recomendados pertenecen a tres marcas. Los resolvers de Go reúnen los identificadores de marca, llaman a `Batcher.LoadMany` una vez y devuelven los nombres en el orden de los productos.

![Una sola consulta de marcas para cuatro fichas de producto](./assets/soroi-server-graphql.gif)

#### Next.js 16.5

<sub>La página utiliza Next.js 16.5.1 y TypeScript, y la ruta está escrita en Go.</sub>

En el [editor de formas de onda](./examples/next/), selecciona el intervalo de 4 a 8 segundos, amplíalo, escúchalo en bucle y expórtalo en WAV. La ruta en Go **analiza la pista una sola vez**. Gracias a `soroi.Fetch`, la vista general y la vista detallada comparten el índice de picos incluso al cambiar el zoom.

![Selección y reproducción en bucle de cuatro segundos de audio con un solo análisis](./assets/soroi-next.gif)

[Ver con sonido](./assets/soroi-next.mp4)

### Servidor local en Go

<sub>Wails v3.1.0 conecta dos ventanas de React 19 con un servicio en Go dentro del mismo proceso de escritorio.</sub>

En el [cliente Git](./examples/wails/), prepara `shortcuts.ts` en la ventana izquierda. La derecha muestra **2 staged** sin cambiar el historial. Pulsa **Commit staged (2)**. La lista de cambios se vacía, el nuevo commit encabeza el historial y ambas ventanas muestran el mismo HEAD.

![Dos ventanas comparten el estado de Git y se actualizan tras el commit](./assets/soroi-wails.gif)

### MCP

<sub>El servidor y el cliente utilizan el SDK de Go para MCP v1.9.0.</sub>

**[Asistente de revisión de PR](./examples/mcp/)**

¿Qué bloquea la PR #42? La prueba de integración agotó el tiempo de espera al conectarse a la base de datos. Cuando se restablece el servicio, el revisor pide al asistente que repita la prueba y le avise si puede fusionar la PR.

#### Servidor MCP

El panel de estado y las dos herramientas de diagnóstico comparten **una sola lectura del informe de CI**. Cuando CI acepta la nueva ejecución, el servidor invalida el informe anterior y el panel muestra `RUNNING`.

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|Cargar informe| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|Nueva ejecución aceptada| invalidate["soroi.Client.Invalidate"]
```

#### Cliente MCP

Al terminar, el panel y la tarea de seguimiento comparten **una sola lectura del recurso MCP**. El asistente comprueba la aprobación y los posibles conflictos antes de confirmar que la PR se puede fusionar.

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["Panel de estado"]
    read --> task["Tarea de seguimiento"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

### Redis

<sub>El ejemplo se conecta a Redis mediante go-redis v9.23.0.</sub>

soroi almacena los resultados en la memoria del proceso. En el ejemplo con dos clientes, el adaptador opcional de Redis permite compartir un perfil de usuario.

```text
source: loading user 7
A first: Alice, shared hits: 0
B first: Alice, shared hits: 1
A again: Alice, shared hits: 1
```

A consulta el origen. B obtiene el perfil de Redis. A vuelve a leerlo desde la memoria local.

## Cómo contribuir

Puedes informar de errores, enviar parches, mejorar la documentación u optimizar el rendimiento. Al informar de un error, incluye un ejemplo mínimo que lo reproduzca y el comportamiento esperado. Para las optimizaciones, adjunta [mediciones antes y después del cambio](./benchmarks/cache_matrix/) con la misma carga de trabajo.

La [guía de contribución](./CONTRIBUTING.md) explica cómo preparar el entorno, ejecutar las pruebas y enviar solicitudes de incorporación de cambios. Respeta el [código de conducta](./CODE_OF_CONDUCT.md) en las conversaciones de la comunidad. Para comunicar una vulnerabilidad en privado, consulta la [guía de seguridad](./SECURITY.md).

## Licencia

Soroi se distribuye bajo la [licencia MIT](./LICENSE). Puedes usarlo, modificarlo y distribuirlo, incluso con fines comerciales. Conserva los avisos de derechos de autor y de permiso en todas las copias o partes sustanciales del software.

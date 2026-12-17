<div align="center">
  <img src="./assets/soroi-ribbon.png" alt="Soroi" width="160" />

  <h1>Soroi</h1>
  <p lang="ja"><em>揃い（そろい）</em></p>

  <p><strong>Gestion des requêtes, déduplication, lecture et écriture du cache, nouvelles tentatives et traitement automatique par lots</strong></p>
  <p>Un client de requêtes typé, sans dépendances externes, pour Go 1.22 et versions ultérieures</p>
  <p>Partagez les données entre composants, regroupez les requêtes identiques et suivez leur état.</p>

  <p>
    <a href="https://waterkyuu.github.io/soroi/"><img src="https://img.shields.io/badge/Docs-soroi-ff8c1a.svg" alt="Docs"/></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"/></a>
    <a href="https://pkg.go.dev/github.com/Waterkyuu/soroi"><img src="https://pkg.go.dev/badge/github.com/Waterkyuu/soroi.svg" alt="Go Reference"/></a>
  </p>
  <p><a href="./README.md">English</a> · <a href="./README.zh-CN.md">简体中文</a> · <a href="./README.ja-JP.md">日本語</a> · <a href="./README.ko-KR.md">한국어</a> · <a href="./README.es-ES.md">Español</a> · <strong>Français</strong></p>
  <p><a href="#fonctionnalités">Fonctionnalités</a> · <a href="#installation">Installation</a></p>
</div>

![Console de mesure des performances](./assets/soroi-benchmark-console.gif)

## Installation

```sh
go get github.com/Waterkyuu/soroi
```

## Pourquoi utiliser soroi ?

Si vous aimez la gestion de l’état des requêtes de tanstack query, la déduplication des requêtes de singleflight, le cache en mémoire d’otter, les chargements par lots de dataloader, les délais progressifs de retry-go ou les limites de concurrence de semaphore, vous aimerez soroi ❤️.

Cette bibliothèque de requêtes tout-en-un pour Go est rapide, puissante et légère. Elle fournit les outils pour gérer les requêtes de votre application, relancer celles qui échouent, regrouper les doublons, interroger vos sources à intervalles réguliers et actualiser les données automatiquement.

| Bibliothèque | Fonction principale | Dans soroi |
| --- | --- | --- |
| tanstack query | Gère les requêtes, les mutations et les actualisations en arrière-plan | `Query` partage l’état et `Mutation` peut actualiser les requêtes associées après une écriture. |
| singleflight | Regroupe les appels simultanés pour une même clé | `Fetch` et `Query` partagent le chargement en cours pour la même clé. |
| otter v2 | Gère le chargement, le rafraîchissement et l’expiration du cache | `StaleTime` règle la fraîcheur, `MaxAge` limite l’âge et `GCTime` nettoie les entrées inactives. |
| ristretto | Gère l’admission et l’éviction selon un budget de coût | `MaxEntries` limite le nombre d’entrées par éviction LRU. |
| dataloader | Regroupe plusieurs recherches par clé en une seule requête | `Batcher` regroupe les clés distinctes et `LoadMany` restitue les résultats dans l’ordre initial. |
| gocache | Enchaîne plusieurs caches | `SharedStore` associe le cache local à un stockage partagé tel que Redis. |
| retry-go | Relance les opérations avec des délais progressifs | `RetryIf` choisit les erreurs et `RetryDelay` règle le délai. |
| semaphore | Limite les accès simultanés à une ressource | `Executor` limite les tâches actives et en attente. |

Quand plusieurs personnes ouvrent le même lien vers une fiche produit, le serveur Go regroupe les demandes par SKU et consulte le catalogue une seule fois. Les visites suivantes réutilisent la description et les caractéristiques en cache.

### Performances

Les [tests de la v0.4.0](https://github.com/Waterkyuu/soroi/releases/tag/v0.4.0) ont utilisé 8 workers et la politique de cache par défaut. Les lectures et les écrasements de valeurs déjà en cache ont été mesurés séparément.

| Opération | 1 clé partagée | 1 024 clés |
| --- | ---: | ---: |
| Lecture (`Get`) | **3.561 ns/op** (280.82 M ops/s) | **5.8815 ns/op** (170.02 M ops/s) |
| Écriture (`Set`) | **203.55 ns/op** (4.91 M ops/s) | **42.56 ns/op** (23.50 M ops/s) |

<sub>Apple M3 Pro · Go 1.27.1 · Médiane de quatre essais de 300 ms. Le débit indiqué cumule les opérations des 8 workers.</sub>

## Fonctionnalités

### Requêtes et abonnements

- [Requêtes typées partagées](./docs/queries.en-US.md) — Un client gère plusieurs types de résultats. Les appels simultanés sur une même clé partagent un chargement et chaque appelant peut annuler son attente avec `context`.
- [État des requêtes](./docs/queries.en-US.md) — Consultez `Snapshot()` ou abonnez-vous à `Updates()` pour suivre les chargements, les actualisations et les erreurs. Les données disponibles restent visibles en cas d’échec.
- [Abonnements multiples](./docs/queries.en-US.md) — `Queries` respecte l’ordre des entrées et `QueriesWithCombine` combine les états dans un résultat du type de votre choix.
- [Interrogation périodique](./docs/query-options.en-US.md#subscription-polling) — Pour chaque clé, les abonnements partagent le plus court `RefetchInterval` positif. Un cycle est ignoré si un chargement est en cours. Le dernier désabonnement actif à cette fonction arrête le minuteur.
- [Requêtes infinies](./docs/infinite-queries.en-US.md) — `InfiniteQuery` ajoute des pages par curseur et actualise les pages chargées. En cas d’échec, les pages existantes restent disponibles.
- [Définitions réutilisables](./docs/query-options.en-US.md) — Partagez clés, fonctions et options avec `QueryDefinition`. Contrôlez le chargement automatique avec `Disable` et `SetEnabled`.
- [Relances et délais](./docs/query-options.en-US.md) — `QueryOptions` configure les conditions de relance, l’attente entre essais et le délai maximal pour chaque appelant.
- [Traitement par lots](./docs/batching.en-US.md) — `Batcher` regroupe les demandes sur des clés distinctes. `LoadMany` accepte une liste de clés et restitue les résultats dans l’ordre initial.

### Cache et synchronisation

- [Lecture et préchargement](./docs/cache.en-US.md) — `Fetch` attend des données fraîches, `Prefetch` précharge le cache et `FetchWithExpiry` conserve une échéance absolue.
- [Accès au cache](./docs/cache.en-US.md) — `Get` lit la valeur conservée, `GetState` renvoie l’état complet et `Set` publie une nouvelle valeur.
- [Capacité et cycle de vie](./docs/cache.en-US.md) — `MaxEntries` limite le cache par éviction LRU. `StaleTime` règle la fraîcheur, `MaxAge` l’âge maximal et `GCTime` le nettoyage des états inactifs.
- [Mises à jour atomiques](./docs/updates.en-US.md) — `Update` transforme une valeur en cache. Si elle change entre-temps, la fonction renvoie `ErrUpdateConflict` et préserve la valeur la plus récente.
- [Mutations](./docs/mutations.en-US.md) — `Mutation` permet de suivre l’écriture, de synchroniser le cache et d’attendre les actualisations associées. Les erreurs d’écriture et de synchronisation sont distinctes.
- [Invalidation et actualisation](./docs/invalidation.en-US.md) — `Invalidate` marque les données comme périmées et actualise les requêtes avec des abonnements actifs. `InvalidateAndWait` attend le résultat de chaque clé.
- [Étiquettes](./docs/query-tags.en-US.md) — Associez fiches, listes et totaux à une étiquette pour les actualiser ensemble tout en conservant des entrées de cache indépendantes.
- [Filtres](./docs/query-filters.en-US.md) — `QueryFilter` sélectionne les requêtes par clé, étiquette ou prédicat pour les invalider, attendre leur actualisation, annuler les chargements ou supprimer les résultats.
- [Cache partagé](./docs/shared-cache.en-US.md) — L’adaptateur Redis gère le partage entre processus, les codecs, les écritures conditionnelles et le recours à la source si le cache échoue.
- [Invalidation entre instances](./docs/shared-invalidation.en-US.md) — Invalidez les clés ou étiquettes distantes. Les autres instances reçoivent une notification via `WatchShared` et actualisent leurs requêtes locales.

### Concurrence et observabilité

- [Limites d’exécution](./docs/execution.en-US.md) — Requêtes, mutations et lots peuvent partager un `Executor`. `MaxConcurrent` limite les tâches actives et `MaxQueued` la file FIFO. Tout dépassement renvoie `ErrQueueFull`.
- [Observabilité](./docs/observability.en-US.md) — `client.Stats()` indique les accès réussis au cache, les requêtes regroupées, les durées de chargement, les échecs, les relances et les nettoyages.
- [Événements de diagnostic](./docs/events.en-US.md) — `SubscribeEvents` permet de suivre par clé les déclencheurs, les sources, les requêtes regroupées et les résultats écartés.

## Premiers pas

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

Le même client gère les résultats `string` et `int`. Chaque clé a son propre type, que `Fetch` déduit de la fonction de chargement. Au second passage, les deux lectures sont servies par le cache.

## Où utiliser soroi ? Partout !

Tous les exemples ci-dessous se trouvent dans le répertoire [`examples`](./examples/).

### Application de bureau

<sub>Cette application de bureau utilise MyGo v1.0.0-beta.10.</sub>

#### Pagination avec mise en cache

Chaque page possède une clé, par exemple `projects/page/1`. L’ouverture des pages 1 et 2 entraîne deux lectures à la source. Au retour sur la première page ou à la réouverture de la liste, `Snapshot()` affiche les lignes immédiatement et **Source requests** reste à **2**.

![Pagination avec mise en cache](./assets/soroi-mygo-cache.gif)

#### Actualisation automatique par étiquette

La fiche du projet et le nombre de validations en attente utilisent deux clés et une étiquette commune, `project:northstar`. **Approve project** invalide cette étiquette une seule fois. Les deux cartes restent lisibles pendant le chargement, puis le statut passe à **Approved** et le compteur de **1 à 0**.

![Actualisation automatique par étiquette](./assets/soroi-mygo-auto-refresh.gif)

#### Déduplication entre les vues

La vue d’ensemble, le sélecteur de projets et l’aperçu s’abonnent à `projects/page/1`. La première vue lance la requête, les deux autres la rejoignent. Les trois reçoivent le même résultat et `client.Stats()` indique **2 requêtes regroupées et 1 chargement**.

![Déduplication entre les vues](./assets/soroi-mygo-request-merging.gif)

### Mobile

<sub>Aperçu mobile de Fyne v2.8.3 · Horaires fictifs</sub>

Consultez les départs de Fujisawa vers Kamakura dans [Kumo Rail](./examples/mobile/). En bas de la liste, `soroi.InfiniteQuery` charge les cinq trains suivants. Ajoutez le train de **09:00** aux favoris et revenez à la liste. Une étoile bleue apparaît et vous retrouvez votre position sans recharger les horaires.

<img src="./assets/soroi-mobile.gif" width="380" alt="Chargement des trains suivants vers Kamakura, ajout du départ de 09:00 aux favoris et retour au même endroit" />

#### Recherche de destination en temps réel

<sub>Aperçu mobile de Fyne · Recherche en direct avec Open-Meteo</sub>

Dans le [sélecteur de destination](./examples/mobile/search/), la saisie passe de **Kama** à **Kamaku**, puis à **Kamakura**. À chaque modification, `Client.Cancel` a annulé la requête HTTP déjà envoyée. La troisième a renvoyé **200 OK**. Une nouvelle recherche de **Kamakura** a utilisé le cache. [Consulter les événements enregistrés](./assets/soroi-mobile-search.csv).

<img src="./assets/soroi-mobile-search.gif" width="380" alt="Deux requêtes annulées, une réponse reçue et une recherche servie par le cache" />

### TUI

#### [Suivi de GitHub Actions](./examples/tui/github_action/)

Suivez six dépôts Go et six dépôts Rust. Au démarrage, l’`Executor` de soroi lance **3 requêtes** vers l’API GitHub et en place **9 en attente**. Dès qu’une requête se termine, la suivante démarre. `Queued` descend jusqu’à zéro tandis que `Active` reste à `3/3`. Le début de la vidéo défile au tiers de la vitesse réelle.

![Trois requêtes GitHub actives et neuf en attente dans Rex](./assets/soroi-tui-github-action.gif)

#### [Gestion des conteneurs Docker](./examples/tui/lazydocker/)

Changez de conteneur avec **↑/↓** et observez le panneau `QUERIES`. L’abonnement à la liste reste actif, tandis que celui aux statistiques passe de `docs-preview` à `edge-proxy`. Après l’arrêt puis le démarrage du proxy, seules les lignes `containers` et `stats/edge-proxy` affichent `Refreshed` dans les colonnes `AFTER STOP` et `AFTER START`.

![Changement d’abonnement et actualisation de deux requêtes Docker dans Rex](./assets/soroi-tui-lazydocker.gif)

### Serveur web

<sub>Ce serveur utilise le paquet net/http de Go.</sub>

Le [service de fiches produit](./examples/server/) utilise `soroi.Fetch` pour partager les lectures par SKU. L’`Executor` autorise deux lectures simultanées du catalogue et une en attente. Si la file est pleine, une demande pour un autre SKU absent du cache reçoit **HTTP 503**. Les réponses du cache et les demandes qui rejoignent une lecture en cours n’occupent aucune place supplémentaire.

![Lectures partagées, accès au cache et limite de concurrence](./assets/soroi-server.gif)

#### Recommandations avec GraphQL

Les quatre produits recommandés proviennent de trois marques. Les résolveurs Go rassemblent les identifiants de marque, appellent `Batcher.LoadMany` une seule fois et renvoient les noms dans l’ordre des produits.

![Une seule consultation du répertoire des marques pour quatre fiches produit](./assets/soroi-server-graphql.gif)

#### Next.js 16.5

<sub>Cette page Next.js 16.5.1 écrite en TypeScript appelle une route Go.</sub>

Dans l’[éditeur de formes d’onde](./examples/next/), sélectionnez le passage de 4 à 8 secondes, zoomez, écoutez-le en boucle et exportez-le au format WAV. La route Go **analyse la piste une seule fois**. Grâce à `soroi.Fetch`, la vue d’ensemble et la vue détaillée partagent le même index de crêtes, quel que soit le niveau de zoom.

![Sélection et lecture en boucle de quatre secondes avec une seule analyse de la piste](./assets/soroi-next.gif)

[Voir la vidéo avec le son](./assets/soroi-next.mp4)

### Serveur Go local

<sub>Wails v3.1.0 relie deux fenêtres React 19 à un service Go dans le même processus de bureau.</sub>

Dans le [client Git](./examples/wails/), indexez `shortcuts.ts` à gauche. La fenêtre de droite affiche **2 staged** sans modifier l’historique. Cliquez sur **Commit staged (2)**. La liste des modifications se vide, le nouveau commit apparaît en tête de l’historique et les deux fenêtres affichent le même HEAD.

![Deux fenêtres partagent l’état de Git et se mettent à jour après le commit](./assets/soroi-wails.gif)

### MCP

<sub>Le serveur et le client utilisent le SDK Go de MCP v1.9.0.</sub>

**[Assistant de revue de PR](./examples/mcp/)**

Pourquoi la PR #42 est-elle bloquée ? Le test d’intégration a dépassé le délai de connexion à la base de données. Une fois le service rétabli, la personne chargée de la revue demande à l’assistant de relancer le test et de lui indiquer si la fusion est possible.

#### Serveur MCP

Le panneau d’état et les deux outils de diagnostic partagent **une seule lecture du rapport de CI**. Dès que la CI accepte la relance, le serveur invalide le rapport précédent et le panneau affiche `RUNNING`.

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|Charger le rapport| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|Relance acceptée| invalidate["soroi.Client.Invalidate"]
```

#### Client MCP

À la fin du test, le panneau et la tâche de suivi partagent **une seule lecture de la ressource MCP**. L’assistant vérifie l’approbation et l’absence de conflits avant de confirmer que la fusion est possible.

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["Panneau d’état"]
    read --> task["Tâche de suivi"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

### Redis

<sub>Cet exemple se connecte à Redis avec go-redis v9.23.0.</sub>

soroi conserve ses résultats dans la mémoire du processus. L’adaptateur Redis facultatif permet à deux clients de partager le même profil utilisateur.

```text
source: loading user 7
A first: Alice, shared hits: 0
B first: Alice, shared hits: 1
A again: Alice, shared hits: 1
```

A charge le profil depuis la source. B le retrouve dans Redis. A le relit ensuite en mémoire locale.

## Contribuer

Les signalements de bugs, correctifs, améliorations de la documentation et optimisations sont les bienvenus. Pour un bug, joignez un exemple minimal qui le reproduit et précisez le comportement attendu. Pour une optimisation, fournissez des [mesures avant et après la modification](./benchmarks/cache_matrix/) avec la même charge de travail.

Le [guide de contribution](./CONTRIBUTING.md) explique comment préparer l’environnement, exécuter les tests et soumettre une demande de fusion. Merci de respecter le [code de conduite](./CODE_OF_CONDUCT.md) dans les échanges. Pour signaler une vulnérabilité en privé, consultez le [guide de sécurité](./SECURITY.md).

## Licence

Soroi est distribué sous [licence MIT](./LICENSE). Vous pouvez l’utiliser, le modifier et le distribuer, y compris à des fins commerciales. Conservez les mentions de droit d’auteur et d’autorisation dans toute copie ou partie substantielle du logiciel.

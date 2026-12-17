<div align="center">
  <img src="./assets/soroi-ribbon.png" alt="Soroi" width="160" />

  <h1>Soroi</h1>
  <p lang="ja"><em>揃い（そろい）</em></p>

  <p><strong>데이터 조회, 중복 요청 제거, 캐시 읽기와 쓰기, 재시도, 자동 일괄 처리를 관리합니다</strong></p>
  <p>Go 1.22 이상에서 사용할 수 있는 외부 의존성 없는 타입 안전 쿼리 클라이언트</p>
  <p>컴포넌트 간에 데이터를 공유하고 중복 요청을 합치며 쿼리 상태를 구독하세요.</p>

  <p>
    <a href="https://waterkyuu.github.io/soroi/"><img src="https://img.shields.io/badge/Docs-soroi-ff8c1a.svg" alt="Docs"/></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"/></a>
    <a href="https://pkg.go.dev/github.com/Waterkyuu/soroi"><img src="https://pkg.go.dev/badge/github.com/Waterkyuu/soroi.svg" alt="Go Reference"/></a>
  </p>
  <p><a href="./README.md">English</a> · <a href="./README.zh-CN.md">简体中文</a> · <a href="./README.ja-JP.md">日本語</a> · <strong>한국어</strong> · <a href="./README.es-ES.md">Español</a> · <a href="./README.fr-FR.md">Français</a></p>
  <p><a href="#기능">기능</a> · <a href="#설치">설치</a></p>
</div>

![터미널에서 실행한 성능 테스트](./assets/soroi-benchmark-console.gif)

## 설치

```sh
go get github.com/Waterkyuu/soroi
```

## soroi를 사용하는 이유

tanstack query의 쿼리 상태 관리, singleflight의 중복 요청 병합, otter의 인메모리 캐시, dataloader의 일괄 조회, retry-go의 재시도 백오프, semaphore의 동시성 제어를 좋아한다면 soroi도 좋아하실 겁니다 ❤️.

soroi는 빠르고 강력하면서도 가벼운 Go용 올인원 쿼리 라이브러리입니다. 애플리케이션의 쿼리 관리, 실패한 요청 재시도, 중복 요청 병합, 폴링, 자동 새로 고침을 위한 다양한 도구를 제공합니다.

| 라이브러리 | 주요 기능 | soroi의 관련 기능 |
| --- | --- | --- |
| tanstack query | 쿼리, 뮤테이션, 백그라운드 갱신 관리 | `Query`로 상태를 공유하고 `Mutation`으로 쓰기 성공 후 관련 쿼리를 갱신할 수 있습니다. |
| singleflight | 같은 키의 동시 호출을 하나로 병합 | 같은 키에 대한 `Fetch`와 `Query`는 진행 중인 조회를 공유합니다. |
| otter v2 | 자동 로딩, 갱신, 캐시 만료 관리 | `StaleTime`으로 최신 상태 유지 시간, `MaxAge`로 최대 수명, `GCTime`으로 유휴 항목 정리를 제어합니다. |
| ristretto | 비용 한도에 따라 캐시 저장 및 퇴출 관리 | `MaxEntries`로 항목 수를 제한하고 LRU로 퇴출합니다. |
| dataloader | 키별 조회를 하나의 요청으로 묶음 | `Batcher`가 서로 다른 키를 묶고 `LoadMany`가 입력 순서대로 결과를 반환합니다. |
| gocache | 여러 캐시 저장소 연결 | `SharedStore`로 로컬 캐시와 Redis 같은 공유 저장소를 함께 사용합니다. |
| retry-go | 실패한 작업의 재시도와 백오프 | `RetryIf`로 오류를 선택하고 `RetryDelay`로 대기 간격을 조절합니다. |
| semaphore | 리소스에 대한 동시 접근 제한 | `Executor`로 실행 수와 대기열 길이를 제한합니다. |

공유된 링크를 통해 여러 사람이 같은 상품 상세 페이지를 열면 Go 서버는 SKU별로 상품 조회를 하나로 합칩니다. 이후 방문자에게는 캐시된 상품 설명과 사양을 반환할 수 있습니다.

### 성능

[v0.4.0 벤치마크](https://github.com/Waterkyuu/soroi/releases/tag/v0.4.0)에서는 기본 캐시 정책과 워커 8개를 사용해 캐시에 미리 저장한 값을 읽는 작업과 덮어쓰는 작업을 각각 측정했습니다.

| 작업 | 핫 키 1개 | 키 1,024개 |
| --- | ---: | ---: |
| 읽기 (`Get`) | **3.561 ns/op** (280.82 M ops/s) | **5.8815 ns/op** (170.02 M ops/s) |
| 덮어쓰기 (`Set`) | **203.55 ns/op** (4.91 M ops/s) | **42.56 ns/op** (23.50 M ops/s) |

<sub>Apple M3 Pro · Go 1.27.1 · 각 테스트를 300 ms씩 4회 실행한 결과의 중앙값입니다. 처리량은 워커 8개의 합계입니다.</sub>

## 기능

### 쿼리와 구독

- [타입 안전한 요청 공유](./docs/queries.en-US.md) — 한 클라이언트가 여러 결과 타입을 관리합니다. 같은 키의 동시 요청은 한 번의 조회를 공유하며 각 호출자는 `context`로 대기를 취소할 수 있습니다.
- [쿼리 상태](./docs/queries.en-US.md) — `Snapshot()`으로 현재 상태를 읽고 `Updates()`로 로딩, 갱신, 오류를 구독합니다. 갱신에 실패해도 사용 가능한 데이터는 유지됩니다.
- [여러 쿼리 구독](./docs/queries.en-US.md) — `Queries`는 입력 순서대로 상태를 반환하고 `QueriesWithCombine`은 원하는 타입의 결과로 조합합니다.
- [구독 폴링](./docs/query-options.en-US.md#subscription-polling) — 같은 키의 구독은 양수인 `RefetchInterval` 중 가장 짧은 간격을 공유합니다. 로딩 중이면 해당 주기를 건너뛰고 활성 폴링 구독이 모두 종료되면 멈춥니다.
- [무한 쿼리](./docs/infinite-queries.en-US.md) — `InfiniteQuery`는 커서로 페이지를 추가하고 이미 읽은 페이지를 갱신합니다. 요청에 실패하면 기존 페이지를 유지합니다.
- [쿼리 정의 재사용](./docs/query-options.en-US.md) — `QueryDefinition`으로 키, 로더, 옵션을 공유합니다. `Disable`과 `SetEnabled`로 자동 로딩을 제어합니다.
- [재시도와 시간 제한](./docs/query-options.en-US.md) — `QueryOptions`로 호출자마다 재시도 조건, 대기 간격, 제한 시간을 지정합니다.
- [자동 일괄 처리](./docs/batching.en-US.md) — `Batcher`는 서로 다른 키의 요청을 묶습니다. `LoadMany`는 키 목록을 받아 입력 순서대로 결과를 반환합니다.

### 캐시와 동기화

- [조회와 미리 가져오기](./docs/cache.en-US.md) — `Fetch`는 최신 데이터를 기다리고 `Prefetch`는 캐시를 미리 채우며 `FetchWithExpiry`는 절대 만료 시각을 유지합니다.
- [캐시 읽기와 쓰기](./docs/cache.en-US.md) — `Get`은 저장된 값을 읽고 `GetState`는 전체 상태를 반환합니다. `Set`은 새 값을 저장하고 구독자에게 알립니다.
- [용량과 수명 주기](./docs/cache.en-US.md) — `MaxEntries`는 LRU 방식으로 용량을 제한합니다. `StaleTime`은 최신 상태 유지 시간, `MaxAge`는 데이터의 최대 수명, `GCTime`은 유휴 상태 정리 시점을 제어합니다.
- [원자적 갱신](./docs/updates.en-US.md) — `Update`는 저장된 값을 변환합니다. 동시에 변경이 발생하면 `ErrUpdateConflict`를 반환하고 더 최근의 값을 보존합니다.
- [뮤테이션](./docs/mutations.en-US.md) — `Mutation`으로 쓰기 상태를 관찰하고 성공 후 캐시를 동기화하며 관련 갱신을 기다릴 수 있습니다. 쓰기 오류와 동기화 오류는 별도로 보고됩니다.
- [무효화와 갱신](./docs/invalidation.en-US.md) — `Invalidate`는 데이터를 오래된 상태로 표시하고 활성 구독이 있는 쿼리를 갱신합니다. `InvalidateAndWait`는 각 키의 결과를 기다립니다.
- [쿼리 태그](./docs/query-tags.en-US.md) — 상세 정보, 목록, 합계에 같은 태그를 붙여 개별 캐시는 유지하면서 함께 갱신합니다.
- [쿼리 필터](./docs/query-filters.en-US.md) — `QueryFilter`로 키, 태그 또는 조건에 따라 무효화, 갱신 대기, 로딩 취소, 결과 삭제 대상을 선택합니다.
- [공유 캐시](./docs/shared-cache.en-US.md) — Redis 어댑터는 프로세스 간 공유, 코덱, 조건부 쓰기, 캐시 장애 시 원본 조회를 지원합니다.
- [인스턴스 간 무효화](./docs/shared-invalidation.en-US.md) — 원격 키나 태그를 무효화하면 다른 인스턴스가 `WatchShared`로 알림을 받고 로컬 쿼리를 갱신합니다.

### 동시성 제어와 관측성

- [Executor 제한](./docs/execution.en-US.md) — 쿼리, 뮤테이션, 일괄 작업이 `Executor`를 공유합니다. `MaxConcurrent`는 실행 수를, `MaxQueued`는 FIFO 대기열 길이를 제한합니다. 한도를 넘으면 `ErrQueueFull`을 반환합니다.
- [관측성](./docs/observability.en-US.md) — `client.Stats()`로 캐시 적중, 요청 병합, 로딩 시간, 실패, 재시도, 정리 횟수를 확인합니다.
- [진단 이벤트](./docs/events.en-US.md) — `SubscribeEvents`로 키별 로딩 원인, 데이터 출처, 요청 합류, 결과 폐기를 추적합니다.

## 시작하기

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

하나의 클라이언트가 `string`과 `int` 결과를 함께 관리합니다. 키마다 결과 타입이 정해지며 `Fetch`가 로더에서 타입을 추론합니다. 두 번째 반복에서는 두 값을 모두 캐시에서 읽습니다.

## soroi는 어디에서 사용할 수 있나요?

아래 예제는 모두 [`examples`](./examples/) 디렉터리에 있습니다.

### 데스크톱 앱

<sub>이 데스크톱 앱은 MyGo v1.0.0-beta.10으로 만들었습니다.</sub>

#### 페이지별 캐시

각 페이지에는 `projects/page/1`과 같은 고유 키가 있습니다. 1페이지와 2페이지를 열면 원본 데이터를 두 번 요청합니다. 1페이지로 돌아가거나 목록을 다시 열면 `Snapshot()`이 행을 즉시 표시하고 **Source requests**는 **2**로 유지됩니다.

![페이지별 캐시](./assets/soroi-mygo-cache.gif)

#### 태그로 자동 갱신

프로젝트 상세 정보와 승인 대기 건수는 서로 다른 키를 쓰지만 `project:northstar` 태그를 공유합니다. **Approve project**를 누르면 태그를 한 번만 무효화합니다. 새 데이터를 받는 동안 두 카드에 이전 값이 남아 있습니다. 이후 상태는 **Approved**로 바뀌고 대기 건수는 **1에서 0으로** 줄어듭니다.

![태그로 자동 갱신](./assets/soroi-mygo-auto-refresh.gif)

#### 여러 화면의 중복 요청 통합

개요, 프로젝트 선택기, 미리보기가 각각 `projects/page/1`을 구독합니다. 첫 화면에서 시작한 요청에 나머지 두 화면이 합류합니다. 세 화면이 같은 결과를 받고 `client.Stats()`에 **요청 병합 2회, 로드 1회**가 기록됩니다.

![여러 화면의 중복 요청 통합](./assets/soroi-mygo-request-merging.gif)

### 모바일

<sub>Fyne v2.8.3 모바일 미리보기 · 예시 시간표</sub>

[Kumo Rail](./examples/mobile/)에서 후지사와발 가마쿠라행 열차를 찾아보세요. 목록 끝까지 스크롤하면 `soroi.InfiniteQuery`가 다음 열차 다섯 편을 불러옵니다. **09:00** 열차를 즐겨찾기에 추가하고 돌아오면 별표가 켜져 있습니다. 목록을 다시 불러올 필요 없이 보던 위치에서 계속 살펴볼 수 있습니다.

<img src="./assets/soroi-mobile.gif" width="380" alt="가마쿠라행 열차를 더 불러오고 09:00 열차를 즐겨찾기에 추가한 뒤 보던 위치로 돌아가는 모습" />

#### 실시간 목적지 검색

<sub>Fyne 모바일 미리보기 · Open-Meteo 실시간 검색</sub>

[목적지 선택 화면](./examples/mobile/search/)에서 **Kama**, **Kamaku**, **Kamakura** 순서로 입력합니다. 검색어가 바뀌자 `Client.Cancel`이 이미 전송한 첫 두 HTTP 요청을 차례로 취소했습니다. 세 번째 요청은 **200 OK**를 반환했고 **Kamakura**를 다시 검색할 때는 캐시를 사용했습니다. [녹화 당시 이벤트 기록 보기](./assets/soroi-mobile-search.csv)

<img src="./assets/soroi-mobile-search.gif" width="380" alt="HTTP 요청 두 건 취소, 한 건 성공, 재검색 시 캐시 사용" />

### TUI

#### [GitHub Actions 모니터](./examples/tui/github_action/)

Go 저장소 6개와 Rust 저장소 6개를 모니터링합니다. 시작할 때 soroi의 `Executor`는 GitHub API 요청 **3개를 동시에 실행**하고 나머지 **9개를 대기열**에 넣습니다. 요청 하나가 끝나면 바로 다음 요청이 시작됩니다. `Active`가 `3/3`으로 유지되는 동안 `Queued`가 0까지 줄어듭니다. 시작 부분은 실제 속도의 3분의 1로 재생됩니다.

![Rex에서 GitHub 요청 3개가 실행되고 9개가 대기하는 모습](./assets/soroi-tui-github-action.gif)

#### [Docker 컨테이너 관리자](./examples/tui/lazydocker/)

**↑/↓** 키로 컨테이너를 전환하면서 `QUERIES` 패널을 확인하세요. 목록 구독은 유지되고 리소스 통계 구독 대상은 `docs-preview`에서 `edge-proxy`로 바뀝니다. 프록시를 중지한 뒤 다시 시작하면 `AFTER STOP`과 `AFTER START` 열에서 `containers`와 `stats/edge-proxy`에만 `Refreshed`가 표시됩니다.

![Rex에서 컨테이너 구독을 전환하고 프록시 중지와 시작 후 관련 쿼리 두 개를 갱신하는 모습](./assets/soroi-tui-lazydocker.gif)

### 웹 서버

<sub>이 웹 서버는 Go의 net/http 패키지를 사용합니다.</sub>

[상품 상세 API](./examples/server/)는 `soroi.Fetch`로 같은 SKU의 조회를 공유합니다. `Executor`는 동시에 두 건의 카탈로그 조회를 허용하고 한 건을 대기시킵니다. 대기열이 가득 차면 캐시에 없는 새 SKU 요청에 **HTTP 503**을 반환합니다. 캐시 적중과 진행 중인 조회에 합류하는 요청은 추가 실행 슬롯을 사용하지 않습니다.

![상품 상세 조회 병합, 캐시 적중 및 동시 실행 제어](./assets/soroi-server.gif)

#### GraphQL 상품 추천

추천 상품 4개에 해당하는 브랜드는 3개입니다. Go 리졸버가 브랜드 ID를 모아 `Batcher.LoadMany`를 한 번 호출하고 상품 표시 순서대로 브랜드 이름을 반환합니다.

![상품 카드 4개의 브랜드를 한 번에 조회](./assets/soroi-server-graphql.gif)

#### Next.js 16.5

<sub>Next.js 16.5.1과 TypeScript로 화면을 만들고 Go로 라우트를 구현했습니다.</sub>

[오디오 파형 편집기](./examples/next/)에서 4초부터 8초까지 구간을 선택해 확대하고, 반복 재생한 뒤 WAV 파일로 내보낼 수 있습니다. Go 라우트는 **전체 트랙을 한 번만 분석**합니다. 전체 파형과 상세 파형은 `soroi.Fetch`로 같은 피크 인덱스를 공유하며 확대 배율을 바꿔도 이를 재사용합니다.

![4초 구간을 선택해 반복 재생하고 배율을 바꿔도 전체 분석 횟수는 1회로 유지됩니다](./assets/soroi-next.gif)

[소리와 함께 보기](./assets/soroi-next.mp4)

### 로컬 Go 서버

<sub>Wails v3.1.0으로 두 React 19 창을 같은 데스크톱 프로세스의 Go 서비스에 연결합니다.</sub>

[Git 클라이언트](./examples/wails/) 왼쪽에서 `shortcuts.ts`를 스테이징하면 오른쪽에 **2 staged**가 표시되고 커밋 기록은 그대로 유지됩니다. **Commit staged (2)** 를 누르면 변경 목록이 비워지고 기록 맨 위에 새 커밋이 나타납니다. 두 창에 같은 HEAD가 표시됩니다.

![Git 상태를 공유하는 두 창에서 커밋 후 변경 목록과 기록이 함께 갱신되는 모습](./assets/soroi-wails.gif)

### MCP

<sub>서버와 클라이언트는 MCP Go SDK v1.9.0으로 구현했습니다.</sub>

**[PR 리뷰 도우미](./examples/mcp/)**

PR #42를 병합할 수 없는 이유는 통합 테스트에서 데이터베이스 연결 시간이 초과되었기 때문입니다. 데이터베이스가 복구되면 리뷰어는 도우미에게 테스트를 다시 실행하고 병합할 수 있는지 알려 달라고 요청합니다.

#### MCP 서버

상태 패널과 두 진단 도구가 보고서를 공유하므로 원인을 파악하는 동안 **CI 보고서를 한 번만 읽습니다**. CI가 재실행 요청을 수락하면 서버는 이전 보고서를 무효화하고 패널에 `RUNNING`이 표시됩니다.

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|보고서 읽기| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|재실행 수락| invalidate["soroi.Client.Invalidate"]
```

#### MCP 클라이언트

재실행이 끝나면 패널과 추적 작업이 **MCP 리소스를 한 번만 읽어** 결과를 공유합니다. 도우미는 승인 여부와 병합 충돌을 확인한 뒤 병합 가능 여부를 알려 줍니다.

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["상태 패널"]
    read --> task["추적 작업"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

### Redis

<sub>go-redis v9.23.0으로 Redis에 연결합니다.</sub>

soroi는 프로세스 메모리에 결과를 캐시합니다. 이 예제에서는 선택적으로 추가할 수 있는 Redis 어댑터를 사용해 두 클라이언트가 같은 사용자 프로필을 공유합니다.

```text
source: loading user 7
A first: Alice, shared hits: 0
B first: Alice, shared hits: 1
A again: Alice, shared hits: 1
```

A는 원본에서 프로필을 읽고 B는 Redis에서 가져옵니다. A가 다시 조회하면 로컬 메모리에서 읽습니다.

## 기여하기

버그 신고, 패치 제출, 문서 개선, 성능 최적화에 참여해 주세요. 버그를 신고할 때는 최소 재현 예제와 기대한 동작을 알려 주세요. 성능을 개선했다면 같은 부하에서 측정한 [변경 전후 벤치마크 결과](./benchmarks/cache_matrix/)를 첨부해 주세요.

개발 환경 설정, 테스트 실행, 풀 리퀘스트 제출 방법은 [기여 가이드](./CONTRIBUTING.md)를 참고하세요. 커뮤니티 토론에서는 [행동 강령](./CODE_OF_CONDUCT.md)을 지켜 주세요. 보안 취약점을 비공개로 신고하려면 [보안 신고 안내](./SECURITY.md)를 확인하세요.

## 라이선스

Soroi는 [MIT 라이선스](./LICENSE)로 배포됩니다. 상업적 목적을 포함해 사용, 수정, 배포할 수 있습니다. 소프트웨어의 모든 사본이나 상당 부분에 저작권 및 허가 고지를 포함해 주세요.

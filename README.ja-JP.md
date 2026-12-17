<div align="center">
  <img src="./assets/soroi-ribbon.png" alt="Soroi" width="160" />

  <h1>Soroi</h1>
  <p lang="ja"><em>揃い（そろい）</em></p>

  <p><strong>データ取得、リクエストの重複排除、キャッシュの読み書き、リトライ、自動バッチ処理を管理</strong></p>
  <p>Go 1.22 以降で使える、外部依存のない型安全なクエリクライアント</p>
  <p>コンポーネント間でデータを共有し、重複するリクエストをまとめ、クエリの状態を購読できます。</p>

  <p>
    <a href="https://waterkyuu.github.io/soroi/"><img src="https://img.shields.io/badge/Docs-soroi-ff8c1a.svg" alt="Docs"/></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License"/></a>
    <a href="https://pkg.go.dev/github.com/Waterkyuu/soroi"><img src="https://pkg.go.dev/badge/github.com/Waterkyuu/soroi.svg" alt="Go Reference"/></a>
  </p>
  <p><a href="./README.md">English</a> · <a href="./README.zh-CN.md">简体中文</a> · <strong>日本語</strong> · <a href="./README.ko-KR.md">한국어</a> · <a href="./README.es-ES.md">Español</a> · <a href="./README.fr-FR.md">Français</a></p>
  <p><a href="#機能">機能</a> · <a href="#インストール">インストール</a></p>
</div>

![パフォーマンス測定用のターミナル画面](./assets/soroi-benchmark-console.gif)

## インストール

```sh
go get github.com/Waterkyuu/soroi
```

## soroi を使う理由

tanstack query のクエリ状態管理、singleflight のリクエスト集約、otter のインメモリキャッシュ、dataloader の一括取得、retry-go のバックオフ、semaphore の並行数制限が好きなら、きっと soroi も気に入るはずです ❤️。

soroi は高速でパワフル、しかも軽量な Go 向けのオールインワンのクエリライブラリです。アプリのクエリ管理、リトライ、リクエストの集約、ポーリング、自動更新に必要なツールがそろっています。

| ライブラリ | 主な機能 | soroi での使い方 |
| --- | --- | --- |
| tanstack query | クエリ、書き込み、バックグラウンド更新の管理 | `Query` で状態を共有し、`Mutation` で書き込み成功後に関連クエリを更新できます。 |
| singleflight | 同じキーへの同時呼び出しを集約 | 同じキーへの `Fetch` と `Query` が進行中の読み込みを共有します。 |
| otter v2 | 自動読み込み、更新、期限切れの管理 | `StaleTime` で鮮度、`MaxAge` で最大保持期間、`GCTime` で未使用状態の回収を制御します。 |
| ristretto | コストに応じたキャッシュの受け入れと追い出し | `MaxEntries` で件数を制限し、LRU で追い出します。 |
| dataloader | キーごとの問い合わせを 1 回のリクエストにまとめる | `Batcher` で異なるキーをまとめ、`LoadMany` で入力順に結果を返します。 |
| gocache | 複数のキャッシュを連結 | `SharedStore` を使ってローカルキャッシュと Redis などの共有ストアを組み合わせます。 |
| retry-go | バックオフを伴う再試行 | `RetryIf` で対象のエラーを選び、`RetryDelay` で間隔を設定します。 |
| semaphore | リソースへの同時アクセス数を制限 | `Executor` で同時実行数と待ち行列の長さを制限します。 |

共有されたリンクから複数の人が同じ商品ページを開くと、Go サーバーは SKU ごとにカタログへの問い合わせをまとめます。後から訪れた人には、キャッシュした商品説明と仕様を返せます。

### パフォーマンス

[v0.4.0 のベンチマーク](https://github.com/Waterkyuu/soroi/releases/tag/v0.4.0)では、デフォルトのキャッシュ設定で 8 つのワーカーを使用し、キャッシュに登録済みのキーの読み取りと上書きを個別に測定しました。

| 操作 | ホットキー 1 個 | 1,024 個のキー |
| --- | ---: | ---: |
| 読み取り (`Get`) | **3.561 ns/op** (280.82 M ops/s) | **5.8815 ns/op** (170.02 M ops/s) |
| 上書き (`Set`) | **203.55 ns/op** (4.91 M ops/s) | **42.56 ns/op** (23.50 M ops/s) |

<sub>Apple M3 Pro · Go 1.27.1 · 各テストを 300 ms ずつ 4 回実行した中央値です。スループットは 8 ワーカーの合計です。</sub>

## 機能

### クエリと購読

- [型安全なリクエスト共有](./docs/queries.en-US.md) — 1 つのクライアントで複数の結果型を扱えます。同じキーへの同時リクエストは読み込みを共有し、各呼び出し元は `context` で待機を取り消せます。
- [クエリの状態](./docs/queries.en-US.md) — `Snapshot()` で現在の状態を読み、`Updates()` で読み込み、更新、エラーを購読します。更新に失敗しても利用可能なデータは残ります。
- [複数クエリの購読](./docs/queries.en-US.md) — `Queries` は入力順に状態を返し、`QueriesWithCombine` はそれらを任意の型の結果にまとめます。
- [ポーリング](./docs/query-options.en-US.md#subscription-polling) — 同じキーの購読は正の `RefetchInterval` のうち最短の間隔を共有します。読み込み中の回は飛ばし、有効なポーリング購読がなくなると停止します。
- [無限クエリ](./docs/infinite-queries.en-US.md) — `InfiniteQuery` でカーソルに沿ってページを追加し、取得済みのページをまとめて更新できます。失敗時は既存のページを保持します。
- [クエリ定義の再利用](./docs/query-options.en-US.md) — `QueryDefinition` でキー、読み込み関数、設定を共有します。自動読み込みは `Disable` と `SetEnabled` で制御します。
- [リトライとタイムアウト](./docs/query-options.en-US.md) — `QueryOptions` で呼び出し元ごとに再試行条件、待機時間、タイムアウトを設定します。
- [自動バッチ処理](./docs/batching.en-US.md) — `Batcher` は異なるキーへのリクエストをまとめます。`LoadMany` はキーの一覧を受け取り、入力順に結果を返します。

### キャッシュと同期

- [読み込みとプリフェッチ](./docs/cache.en-US.md) — `Fetch` は新鮮なデータを待ち、`Prefetch` は事前に読み込み、`FetchWithExpiry` は指定された有効期限を保持します。
- [キャッシュの読み書き](./docs/cache.en-US.md) — `Get` は値を、`GetState` は状態全体を取得します。`Set` は新しい値を保存して購読者に通知します。
- [容量とライフサイクル](./docs/cache.en-US.md) — `MaxEntries` は LRU で容量を制限します。`StaleTime` は鮮度、`MaxAge` はデータの最大保持期間、`GCTime` は未使用状態の回収時期を制御します。
- [アトミック更新](./docs/updates.en-US.md) — `Update` で既存の値を変換します。競合時には `ErrUpdateConflict` が返り、新しい値を保持します。
- [ミューテーション](./docs/mutations.en-US.md) — `Mutation` で書き込みを監視し、成功後にキャッシュを同期します。更新完了を待つこともでき、書き込みと同期のエラーは別々に報告されます。
- [無効化と更新](./docs/invalidation.en-US.md) — `Invalidate` でデータを古い状態にし、購読中のクエリを更新します。`InvalidateAndWait` はキーごとの更新結果を待ちます。
- [クエリタグ](./docs/query-tags.en-US.md) — 詳細、一覧、集計に共通のタグを付け、個別のキャッシュを保ちながら一括更新します。
- [クエリの絞り込み](./docs/query-filters.en-US.md) — `QueryFilter` でキー、タグ、条件を指定し、無効化、更新待ち、キャンセル、削除をまとめて行えます。
- [共有キャッシュ](./docs/shared-cache.en-US.md) — Redis アダプターはプロセス間の共有、コーデック、条件付き書き込み、障害時のデータソースへのフォールバックに対応します。
- [インスタンス間の無効化](./docs/shared-invalidation.en-US.md) — リモートのキーやタグを無効化すると、他のインスタンスが `WatchShared` で通知を受けてローカルのクエリを更新します。

### 並行実行と可観測性

- [Executor の制限](./docs/execution.en-US.md) — クエリ、書き込み、バッチで `Executor` を共有できます。`MaxConcurrent` は実行数、`MaxQueued` は FIFO キュー長を制限し、上限を超えると `ErrQueueFull` が返ります。
- [可観測性](./docs/observability.en-US.md) — `client.Stats()` でキャッシュヒット、合流件数、読み込み時間、失敗、再試行、回収の統計を確認できます。
- [診断イベント](./docs/events.en-US.md) — `SubscribeEvents` で読み込みの契機、取得元、合流、結果の破棄をキーごとに追跡します。

## クイックスタート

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

1 つのクライアントで `string` と `int` の両方を扱えます。結果の型はキーごとに決まり、`Fetch` が読み込み関数から推論します。2 回目はどちらもキャッシュにヒットします。

## soroi はどこで使える？

以下のサンプルはすべて [`examples`](./examples/) ディレクトリにあります。

### デスクトップ

<sub>このデスクトップアプリは MyGo v1.0.0-beta.10 で構築しています。</sub>

#### ページごとのキャッシュ

各ページは `projects/page/1` のように個別のキーを持ちます。1 ページ目と 2 ページ目を開くとデータソースへのリクエストは 2 回です。前のページに戻っても、一覧を開き直しても、`Snapshot()` が行をすぐに表示し、**Source requests** は **2** のままです。

![ページごとのキャッシュ](./assets/soroi-mygo-cache.gif)

#### タグによる自動更新

プロジェクト詳細と承認待ち件数は異なるキーを使い、`project:northstar` タグを共有します。**Approve project** を押すと、そのタグを 1 回だけ無効化します。更新中も両方のカードに前の値が残り、完了すると状態は **Approved** に、承認待ちは **1 件から 0 件**になります。

![タグによる自動更新](./assets/soroi-mygo-auto-refresh.gif)

#### 複数のビューからのリクエストを集約

概要、プロジェクト選択、プレビューがそれぞれ `projects/page/1` を購読します。最初のビューが読み込みを開始し、残りの 2 つが合流します。3 つのビューに同じ結果が届き、`client.Stats()` には **合流 2 回、読み込み 1 回**と記録されます。

![複数のビューからのリクエストを集約](./assets/soroi-mygo-request-merging.gif)

### モバイル

<sub>Fyne v2.8.3 のモバイルプレビュー · サンプル時刻表</sub>

[Kumo Rail](./examples/mobile/) で藤沢から鎌倉までの電車を探します。一覧の下までスクロールすると、`soroi.InfiniteQuery` が次の 5 本を読み込みます。**09:00** 発の電車をお気に入りに登録して戻ると、星印が付いています。一覧を読み込み直さずに、同じ位置から続きを見られます。

<img src="./assets/soroi-mobile.gif" width="380" alt="鎌倉行きの電車を追加で読み込み、09:00 発をお気に入りに登録して元の位置に戻る様子" />

#### 目的地のリアルタイム検索

<sub>Fyne モバイルプレビュー · Open-Meteo のリアルタイム検索</sub>

[目的地の選択画面](./examples/mobile/search/)で **Kama**、**Kamaku**、**Kamakura** と入力を進めます。入力が変わるたびに `Client.Cancel` が送信済みのリクエストを取り消し、3 件目で **200 OK** が返りました。もう一度 **Kamakura** を検索するとキャッシュが使われます。[録画時のイベント記録](./assets/soroi-mobile-search.csv)

<img src="./assets/soroi-mobile-search.gif" width="380" alt="送信済みのリクエストを 2 件取り消し、3 件目が成功。再検索ではキャッシュを利用" />

### TUI

#### [GitHub Actions モニター](./examples/tui/github_action/)

Go と Rust のリポジトリを 6 件ずつ監視します。起動時に soroi の `Executor` が GitHub API へのリクエストを **3 件同時に実行**し、残りの **9 件**を待機させます。1 件が完了するたびに次のリクエストが始まり、`Active` は `3/3` のまま `Queued` が 0 まで減ります。冒頭は実際の 3 分の 1 の速度で再生します。

![Rex で GitHub へのリクエストが 3 件実行中、9 件待機中の状態から順次完了する様子](./assets/soroi-tui-github-action.gif)

#### [Docker コンテナ管理](./examples/tui/lazydocker/)

**↑/↓** でコンテナを切り替え、`QUERIES` を確認します。一覧の購読は続き、リソース統計の購読先が `docs-preview` から `edge-proxy` に変わります。プロキシを停止してから起動すると、`AFTER STOP` と `AFTER START` の両方で `containers` と `stats/edge-proxy` だけに `Refreshed` と表示されます。

![Rex でコンテナの購読先を切り替え、停止と起動の後に関連する 2 件のクエリを更新](./assets/soroi-tui-lazydocker.gif)

### Web サーバー

<sub>この Web サーバーは Go の net/http パッケージを使用しています。</sub>

[商品詳細 API](./examples/server/) は `soroi.Fetch` で同じ SKU の読み込みを共有します。`Executor` はカタログへの同時アクセスを 2 件に制限し、さらに 1 件を待機させます。待ち行列が満杯のとき、未取得の別の SKU には **HTTP 503** を返します。キャッシュの利用や進行中の読み込みへの参加に追加の実行枠は不要です。

![商品詳細の読み込みの共有、キャッシュヒット、同時実行数の制限](./assets/soroi-server.gif)

#### GraphQL によるおすすめ商品

おすすめの 4 商品は 3 つのブランドに属します。Go のリゾルバーはブランド ID を集めて `Batcher.LoadMany` を 1 回呼び出し、商品の表示順にブランド名を返します。

![4 枚の商品カードでブランドの一括取得を共有](./assets/soroi-server-graphql.gif)

#### Next.js 16.5

<sub>Next.js 16.5.1 と TypeScript でページを、Go でルートを実装しています。</sub>

[波形エディター](./examples/next/)で 4 秒から 8 秒までの区間を選択し、波形を拡大してループ再生した後、WAV ファイルに書き出せます。Go ルートが**音源全体を解析するのは 1 回だけ**です。全体表示と拡大表示は `soroi.Fetch` を通じて同じピーク値のインデックスを共有し、倍率を変えても再利用します。

![4 秒間の音声を選択してループ再生し、拡大率を変えても解析回数は 1 回のまま](./assets/soroi-next.gif)

[音声付きの動画を見る](./assets/soroi-next.mp4)

### ローカル Go サーバー

<sub>Wails v3.1.0 を使い、2 つの React 19 ウィンドウから同じプロセス内の Go サービスを呼び出します。</sub>

[Git クライアント](./examples/wails/)の左側で `shortcuts.ts` をステージすると、右側の表示は **2 staged** に変わり、コミット履歴はそのままです。**Commit staged (2)** を押すと変更一覧が空になり、履歴の先頭に新しいコミットが表示されます。両方のウィンドウで HEAD が一致します。

![Git の状態を共有する 2 つのウィンドウがコミット後に更新される様子](./assets/soroi-wails.gif)

### MCP

<sub>サーバーとクライアントには MCP Go SDK v1.9.0 を使用しています。</sub>

**[PR レビューアシスタント](./examples/mcp/)**

PR #42 をマージできない原因は、結合テストでデータベースへの接続がタイムアウトしたことでした。データベースの復旧後、レビュアーはアシスタントにテストの再実行とマージ可否の確認を依頼します。

#### MCP サーバー

ステータスパネルと 2 つの診断ツールがレポートを共有するため、原因の調査に必要な **CI レポートの読み取りは 1 回**です。CI が再実行を受け付けると、サーバーは古いレポートを無効化し、パネルに `RUNNING` が表示されます。

```mermaid
flowchart LR
    readiness[get_merge_readiness] --> fetch["soroi.Fetch"]
    failures[get_failed_checks] --> fetch
    fetch -->|レポート取得| ci["CI API"]
    rerun[rerun_failed_checks] --> ci
    ci -->|再実行を受理| invalidate["soroi.Client.Invalidate"]
```

#### MCP クライアント

再実行が終わると、パネルと追跡タスクは **1 回の MCP リソース読み取り**で結果を共有します。アシスタントは承認状況と競合の有無を確認し、マージできるかどうかを報告します。

```mermaid
flowchart TD
    updated["notifications/resources/updated"] --> invalidate["cache.Invalidate(uri)"]
    invalidate --> read["resources/read × 1"]
    read --> panel["ステータスパネル"]
    read --> task["追跡タスク"]
    task -->|PASSED| readiness[get_merge_readiness]
    task -->|FAILED| failures[get_failed_checks]
```

### Redis

<sub>go-redis v9.23.0 で Redis に接続しています。</sub>

soroi はプロセス内のメモリに結果を保持します。2 クライアントの例では、オプションの Redis アダプターで 1 件のユーザー情報を共有します。

```text
source: loading user 7
A first: Alice, shared hits: 0
B first: Alice, shared hits: 1
A again: Alice, shared hits: 1
```

A はデータソースから、B は Redis から読み取り、A の 2 回目の読み取りにはローカルメモリを使います。

## 貢献方法

不具合の報告、パッチの提出、ドキュメントの改善、性能改善を歓迎します。不具合の報告には最小限の再現例と期待する動作を、性能改善には同じ負荷で測定した[変更前後のベンチマーク結果](./benchmarks/cache_matrix/)を添えてください。

開発環境の構築、テスト、プルリクエストの手順は[貢献ガイド](./CONTRIBUTING.md)をご覧ください。議論に参加する際は[行動規範](./CODE_OF_CONDUCT.md)をお守りください。脆弱性の非公開報告については[セキュリティ報告ガイド](./SECURITY.md)をご参照ください。

## ライセンス

Soroi は [MIT ライセンス](./LICENSE)の下で公開されています。商用を含め、利用、変更、再配布が可能です。ソフトウェアのすべての複製物または実質的な部分に、著作権表示と許諾表示を含めてください。

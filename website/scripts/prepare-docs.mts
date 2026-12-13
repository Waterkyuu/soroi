import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

export interface Chapter {
	id: string;
	zh: string;
	en: string;
	description: { en: string; "zh-CN": string };
}

export const chapters: Chapter[] = [
	{
		id: "getting-started",
		zh: "开始使用",
		en: "Getting started",
		description: {
			en: "Install soroi for Go 1.22+ and create your first typed query. Learn how one client shares cached data, deduplicates requests, and refreshes stale results.",
			"zh-CN":
				"安装适用于 Go 1.22 及以上版本的 soroi，创建第一个类型安全查询，了解如何通过一个客户端共享缓存、合并请求并在后台刷新过期数据。",
		},
	},
	{
		id: "queries",
		zh: "查询与条件请求",
		en: "Queries & conditions",
		description: {
			en: "Use typed queries in Go with soroi. Subscribe to ordered independent states with Queries, define typed projections with QueriesWithCombine, and control loading and refreshes.",
			"zh-CN":
				"使用 soroi 在 Go 中创建类型安全查询，通过 Queries 按顺序订阅独立状态，通过 QueriesWithCombine 自定义类型化组合结果，并控制加载与刷新。",
		},
	},
	{
		id: "infinite-queries",
		zh: "分页追加查询",
		en: "Infinite queries",
		description: {
			en: "Load more task pages with soroi InfiniteQuery in Go. Share accumulated pages, manage cursors, retain data after failures, and refresh the loaded sequence.",
			"zh-CN":
				"使用 soroi InfiniteQuery 在 Go 中追加任务页，共享累积数据、管理游标，在失败时保留已有页，并刷新已加载序列。",
		},
	},
	{
		id: "cache",
		zh: "缓存与生命周期",
		en: "Cache & lifecycle",
		description: {
			en: "Manage the soroi shared cache in Go: read and write typed data, prefetch results, configure freshness, LRU eviction and maximum age, and release resources.",
			"zh-CN":
				"管理 soroi 的 Go 共享缓存：读写类型安全数据、预取结果，配置新鲜时间、自动清理、LRU 容量淘汰与最大数据年龄，并正确释放资源。",
		},
	},
	{
		id: "invalidation",
		zh: "失效与刷新",
		en: "Invalidation & refresh",
		description: {
			en: "Invalidate soroi queries by key, batch, or predicate. Await post-invalidation refreshes and coalesce bounded follow-up loads after mutations.",
			"zh-CN":
				"在 Go 中使用 soroi 按键、批量或条件使缓存失效，等待关联刷新，并在加载期间失效后执行有界补刷。",
		},
	},
	{
		id: "shared-cache",
		zh: "共享结果缓存",
		en: "Shared result cache",
		description: {
			en: "Configure optional Redis result caching for typed soroi queries. Preserve source freshness, invalidate shared keys, fence obsolete writes, and handle cache failures.",
			"zh-CN":
				"为 soroi 类型化查询配置可选 Redis 结果缓存，保留数据源新鲜期，按 key 共享失效，拒绝旧值回填并处理缓存故障。",
		},
	},
	{
		id: "query-filters",
		zh: "统一查询筛选",
		en: "Query filters",
		description: {
			en: "Reuse soroi QueryFilter selections across invalidation, awaited refresh, cancellation, and removal in Go. Combine exact keys and predicates with tenant-scoped query keys.",
			"zh-CN":
				"在 Go 中通过 soroi QueryFilter 为失效、等待刷新、取消和删除复用同一组查询筛选，结合精确键、条件函数和包含租户范围的查询键。",
		},
	},
	{
		id: "shared-invalidation",
		zh: "共享失效通知与标签",
		en: "Shared invalidation & tags",
		description: {
			en: "Receive soroi Redis invalidation notifications, register remote query tags, recover from connection gaps, and manage watcher ownership and conditional generation checks.",
			"zh-CN":
				"接收 soroi Redis 失效通知，登记远端查询标签，修复连接中断区间，管理 watcher 生命周期并执行原子版本校验。",
		},
	},
	{
		id: "query-tags",
		zh: "查询标签",
		en: "Query tags",
		description: {
			en: "Group related soroi queries with Definition.Tags and select labels through QueryFilter for invalidation, awaited refresh, cancellation, and removal in Go.",
			"zh-CN":
				"在 Go 中通过 soroi Definition.Tags 声明关联查询分组，使用 QueryFilter 按标签失效、等待刷新、取消和删除，并管理标签登记与生命周期。",
		},
	},
	{
		id: "observability",
		zh: "可观测性",
		en: "Observability",
		description: {
			en: "Measure soroi activity in Go with per-client statistics: cache hits, shared requests, load outcomes and duration, retries, and cache cleanup counts.",
			"zh-CN":
				"通过 soroi 的客户端统计衡量 Go 缓存收益，查看命中、请求合并、加载结果与耗时、重试和缓存清理次数。",
		},
	},
	{
		id: "events",
		zh: "诊断事件",
		en: "Diagnostic events",
		description: {
			en: "Subscribe to soroi diagnostic events in Go. Filter by key, trace load causes and shared requests, inspect retries and removals, and monitor bounded event delivery.",
			"zh-CN":
				"订阅 soroi 的 Go 诊断事件，按 key 过滤，记录加载来源与原因、请求合并、重试及缓存删除，并监控有界事件投递。",
		},
	},
	{
		id: "wails",
		zh: "Wails 本地后端",
		en: "Wails local backend",
		description: {
			en: "Run a Wails desktop app with React and soroi. Share one directory scan across five panels, refresh two windows after a write, and keep the last report during retries.",
			"zh-CN":
				"运行基于 React 和 soroi 的 Wails 桌面应用。让五个面板共享一次目录扫描，写入后同步刷新两个窗口，重试期间保留上次的报告。",
		},
	},
	{
		id: "versioning",
		zh: "版本与升级规则",
		en: "Versioning & upgrades",
		description: {
			en: "Understand soroi's version policy: public API compatibility, v0 and stable release rules, deprecations, supported Go versions, and upgrade guidance.",
			"zh-CN":
				"了解 soroi 的版本与升级规则：公开 API 兼容性、v0 与稳定版本的发布规则、弃用策略、Go 版本支持和升级方式。",
		},
	},
	{
		id: "query-options",
		zh: "查询配置",
		en: "Query options",
		description: {
			en: "Create reusable typed queries with soroi QueryDefinition and shared QueryOptions across reading, subscribing, and prefetching in Go. Configure freshness, retries, timeouts, and automatic loading.",
			"zh-CN":
				"在 Go 中通过 soroi QueryDefinition 创建可复用的类型化查询，并在读取、订阅和预加载间共享 QueryOptions，配置新鲜期、重试、超时和自动加载。",
		},
	},
	{
		id: "batching",
		zh: "自动批量加载",
		en: "Automatic batch loading",
		description: {
			en: "Group concurrent soroi loads or load known keys with LoadMany in Go. Configure bounded bulk callbacks, handle ordered per-key outcomes, and integrate batching with cached queries.",
			"zh-CN":
				"使用 soroi 在 Go 中合并并发加载，或通过 LoadMany 加载已知 key。限制批次大小，按输入顺序处理逐 key 结果，并与查询缓存及取消策略集成。",
		},
	},
	{
		id: "performance-console",
		zh: "性能压测终端",
		en: "Performance console",
		description: {
			en: "Run soroi stress workloads over a million-record dataset. Compare throughput, allocations, cache hits, and actual loads for cache reads, shared loads, batching, and mixed traffic.",
			"zh-CN":
				"使用百万条记录运行 soroi 性能压测终端，按缓存读取、请求合并、批量读取和混合读写比较吞吐量、内存分配、缓存命中及实际加载次数。",
		},
	},
	{
		id: "updates",
		zh: "原子缓存更新",
		en: "Atomic cache updates",
		description: {
			en: "Transform cached values with revision checks and explicit conflicts in soroi.",
			"zh-CN": "使用 soroi 在锁外转换已有缓存值，通过版本检查识别并发修改，防止覆盖新数据。",
		},
	},
	{
		id: "mutations",
		zh: "写入与关联失效",
		en: "Mutations & synchronization",
		description: {
			en: "Execute typed soroi mutations, observe write state, and synchronize associated queries after a confirmed commit.",
			"zh-CN":
				"使用 soroi 执行类型安全写入、订阅执行状态，并在提交成功后更新缓存、使关联查询失效。",
		},
	},
	{
		id: "execution",
		zh: "执行并发预算",
		en: "Execution budgets",
		description: {
			en: "Bound soroi loader, mutation, and batch concurrency with reusable execution budgets, FIFO queues, and cancellation.",
			"zh-CN": "通过 soroi 可共享的执行预算限制查询、写入和批次并发，管理 FIFO 排队、过载与取消。",
		},
	},
	{
		id: "server",
		zh: "秒杀库存 API",
		en: "Flash sale inventory API",
		description: {
			en: "Run a Go HTTP server with soroi. Share one stock read across 100 requests, limit concurrent loads and publish the remaining inventory after checkout.",
			"zh-CN":
				"用 soroi 运行 Go HTTP 服务，让 100 次同款查询共享一次库存读取，限制回源并发，并在成交后发布剩余库存。",
		},
	},
	{
		id: "next",
		zh: "Next.js Go 路由",
		en: "Next.js Go routes",
		description: {
			en: "Use soroi in a Next.js Go route to share a single PNG render across ten requests and inspect cache hits in the browser.",
			"zh-CN":
				"在 Next.js Go 路由中使用 soroi，让 10 个请求共享一次 PNG 渲染，在浏览器中查看请求合并与缓存命中次数。",
		},
	},
	{
		id: "tui",
		zh: "Bubble Tea 终端界面",
		en: "Bubble Tea TUI",
		description: {
			en: "Run a Bubble Tea light show with 10,000 soroi subscriptions, keep the last formation through an outage and inspect a discarded response.",
			"zh-CN":
				"用 Bubble Tea 和 soroi 的 10,000 个订阅运行终端灯光秀，观察断源时保留的队形与迟到响应的处理。",
		},
	},
	{
		id: "mcp",
		zh: "MCP 服务端与客户端",
		en: "MCP server and client",
		description: {
			en: "Share one CI report across two MCP tools with soroi, then refresh 100 local watchers when a pull request's checks pass.",
			"zh-CN":
				"用 soroi 让两个 MCP 工具共享一份 CI 报告，检查通过后用一条资源通知刷新 100 个本地订阅。",
		},
	},
	{
		id: "service-integrations",
		zh: "HTTP、gRPC 与遥测接入",
		en: "HTTP, gRPC & telemetry",
		description: {
			en: "Integrate soroi into HTTP and gRPC services with injected OpenTelemetry tracing and Prometheus query metrics, without adding dependencies to the core library.",
			"zh-CN":
				"将 soroi 接入 HTTP 与 gRPC 服务，注入 OpenTelemetry 链路追踪并暴露 Prometheus 查询指标，保持核心库零依赖。",
		},
	},
];

// Adapt repository documentation without creating another maintained copy.
export function prepareMarkdown(
	source: string,
	chapter: Chapter,
	locale: string,
	position: number,
	branch: string,
) {
	const label = chapter[locale === "en" ? "en" : "zh"];
	const suffix = locale === "en" ? "en-US" : "zh-CN";
	const title = source.match(/^# (.+)$/m)?.[1] ?? label;
	const header = [
		"---",
		`title: ${JSON.stringify(title)}`,
		`description: ${JSON.stringify(chapter.description[locale === "en" ? "en" : "zh-CN"])}`,
		`sidebar: { label: ${JSON.stringify(label)}, order: ${position} }`,
		`editUrl: https://github.com/Waterkyuu/soroi/edit/${branch}/docs/${chapter.id}.${suffix}.md`,
		"---",
		"",
	];
	// Keep repository-only benchmark references out of the published guides.
	const body = source
		.replace(/^- \[[^\n]+\]\(business-benchmarks\.(?:en-US|zh-CN)\.md\)[^\n]*(?:\n|$)/gm, "")
		.replace(/^# .+\n*/, "")
		.replace(/^\[(?:English|简体中文)\].*$/gm, "")
		.replace(/\]\(([^)]+)\.(?:en-US|zh-CN)\.md(#[^)]*)?\)/g, (_, name, anchor) => {
			const prefix = locale === "en" ? "/soroi/docs/" : "/soroi/zh-CN/docs/";
			const route = name === "getting-started" ? "" : `${name}/`;
			return `](${prefix}${route}${anchor ?? ""})`;
		})
		.replace(
			/\]\(\.\.\/([^)]*\.(?:go|jsonl))\)/g,
			`](https://github.com/Waterkyuu/soroi/blob/${branch}/$1)`,
		)
		.replace(
			/\]\(\.\.\/((?:examples|benchmarks)\/[^)]*\/)\)/g,
			`](https://github.com/Waterkyuu/soroi/tree/${branch}/$1)`,
		);
	return header.join("\n") + body;
}

// Regenerate only the ignored directories owned by this build step.
export async function prepareDocs(root: string) {
	const branch = process.env.DOCS_REF || "waterkyuu/feat/docs-site";
	const generated = path.join(root, "src/content/docs");
	await rm(generated, { recursive: true, force: true });
	for (const locale of ["en", "zh-CN"]) {
		const localeRoot = locale === "en" ? generated : path.join(generated, "zh-CN");
		const destination = path.join(localeRoot, "docs");
		await mkdir(destination, { recursive: true });
		for (const [position, chapter] of chapters.entries()) {
			const suffix = locale === "en" ? "en-US" : "zh-CN";
			const source = await readFile(
				path.join(root, "../docs", `${chapter.id}.${suffix}.md`),
				"utf8",
			);
			await writeFile(
				path.join(destination, chapter.id === "getting-started" ? "index.md" : `${chapter.id}.md`),
				prepareMarkdown(source, chapter, locale, position + 1, branch),
			);
		}
		const component =
			locale === "en" ? "../../components/home.astro" : "../../../components/home.astro";
		await writeFile(
			path.join(localeRoot, "index.mdx"),
			[
				"---",
				`title: ${JSON.stringify(locale === "en" ? "Typed Query Client and Shared Cache for Go" : "Go 类型安全查询客户端与共享缓存")}`,
				`description: ${JSON.stringify(
					locale === "en"
						? "soroi is a typed query client for Go with a shared in-memory cache, request deduplication, background refresh, and flexible invalidation. Zero core dependencies."
						: "soroi 是适用于 Go 的类型安全查询客户端，提供进程内共享缓存、请求合并、后台刷新与灵活的缓存失效机制，核心库零依赖。",
				)}`,
				"template: splash",
				"editUrl: false",
				"head:",
				"  - tag: meta",
				"    attrs: { property: 'og:type', content: website }",
				"---",
				"",
				`import Home from '${component}';`,
				"",
				`<Home chinese={${locale === "zh-CN"}} />`,
				"",
			].join("\n"),
		);
	}
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
	await prepareDocs(path.resolve(path.dirname(fileURLToPath(import.meta.url)), ".."));
}

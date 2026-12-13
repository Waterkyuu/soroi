import test from "node:test";
import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";
import { gunzipSync } from "node:zlib";
import { chapters } from "../scripts/prepare-docs.mts";

const build = path.resolve("build");
const pagesPerLanguage = chapters.length + 1;

async function htmlFiles(directory: string): Promise<string[]> {
	const files: string[] = [];
	for (const item of await readdir(directory, { withFileTypes: true })) {
		const file = path.join(directory, item.name);
		if (item.isDirectory()) files.push(...(await htmlFiles(file)));
		else if (item.name.endsWith(".html")) files.push(file);
	}
	return files;
}

async function assertDestination(destination: string, currentFile: string) {
	if (
		destination.startsWith("https://") ||
		destination.startsWith("http://") ||
		destination.startsWith("mailto:")
	)
		return;
	const url = new URL(
		destination,
		"https://waterkyuu.github.io/soroi/" + path.relative(build, currentFile),
	);
	assert.ok(url.pathname.startsWith("/soroi/"), `Link escaped the repository base: ${destination}`);
	let relative = decodeURIComponent(url.pathname.slice("/soroi/".length));
	if (relative.endsWith("/") || !relative) relative += "index.html";
	const content = await readFile(path.join(build, relative), "utf8");
	if (url.hash) {
		const anchor = decodeURIComponent(url.hash.slice(1));
		assert.ok(content.includes(`id="${anchor}"`), `Missing heading ${destination}`);
	}
}

test("every published page has server-rendered content and working internal links", async () => {
	const english = await readFile(path.join(build, "index.html"), "utf8");
	assert.match(english, /<html\b[^>]*lang="en"/);
	assert.ok(english.includes("Go queries, made simple."));
	const chinese = await readFile(path.join(build, "zh-CN/index.html"), "utf8");
	assert.match(chinese, /<html\b[^>]*lang="zh-CN"/);
	assert.ok(chinese.includes("Go 查询，简单一点。"));
	for (const slug of ["queries", "query-options", "batching", "execution", "observability"]) {
		assert.ok(english.includes(`href="/soroi/docs/${slug}/"`));
		assert.ok(chinese.includes(`href="/soroi/zh-CN/docs/${slug}/"`));
	}
	const files = await htmlFiles(build);
	assert.equal(
		files.filter((file) => file.endsWith("index.html")).length,
		2 * pagesPerLanguage,
		"Each language must publish one homepage and all guides without fallback duplicates",
	);
	for (const file of files) {
		const html = await readFile(file, "utf8");
		if (!html.includes("data-pagefind-body")) continue;
		assert.match(html, /<h1\b/);
		assert.ok(!html.includes("React Query"), "Documentation contains an unrelated comparison");
		for (const match of html.matchAll(/(?:href|src)="([^"]+)"/g)) {
			await assertDestination(match[1].replaceAll("&amp;", "&"), file);
		}
	}
});

test("content pages publish distinct localized metadata and a usable sharing image", async () => {
	const descriptions = new Set<string>();
	for (const locale of ["en", "zh-CN"]) {
		const prefix = locale === "en" ? "" : "zh-CN/";
		for (const route of [
			"",
			"docs/",
			"docs/queries/",
			"docs/infinite-queries/",
			"docs/query-options/",
			"docs/query-filters/",
			"docs/query-tags/",
			"docs/cache/",
			"docs/shared-cache/",
			"docs/shared-invalidation/",
			"docs/invalidation/",
			"docs/observability/",
			"docs/events/",
			"docs/batching/",
			"docs/updates/",
			"docs/mutations/",
			"docs/execution/",
			"docs/performance-console/",
			"docs/versioning/",
		]) {
			const html = await readFile(path.join(build, prefix, route, "index.html"), "utf8");
			const title = html.match(/<title>([^<]+)<\/title>/)?.[1];
			assert.ok(title && title !== "soroi | soroi", `Missing descriptive title: ${prefix}${route}`);
			const metadata = [...html.matchAll(/<meta\b[^>]*>/g)].map((match) => match[0]);
			assert.match(html, /<link\b[^>]*rel="shortcut icon"[^>]*href="\/soroi\/soroi-ribbon\.png"/);
			const descriptionTags = metadata.filter((tag) => tag.includes('name="description"'));
			assert.equal(descriptionTags.length, 1);
			const description = descriptionTags[0].match(/content="([^"]+)"/)?.[1];
			assert.ok(description, `Missing description: ${prefix}${route}`);
			assert.ok(!descriptions.has(description), `Repeated description: ${prefix}${route}`);
			descriptions.add(description);
			assert.match(description, /soroi/);
			assert.equal(/[\u4e00-\u9fff]/u.test(description), locale === "zh-CN");
			for (const attribute of ['property="og:image"', 'name="twitter:image"']) {
				const images = metadata.filter((tag) => tag.includes(attribute));
				assert.equal(images.length, 1);
				assert.ok(
					images[0].includes('content="https://waterkyuu.github.io/soroi/soroi-ribbon.png"'),
				);
			}
			const cards = metadata.filter((tag) => tag.includes('name="twitter:card"'));
			assert.equal(cards.length, 1);
			assert.ok(cards[0].includes('content="summary"'));
			if (!route) {
				assert.match(title, /Go/);
				const types = metadata.filter((tag) => tag.includes('property="og:type"'));
				assert.equal(types.length, 1);
				assert.ok(types[0].includes('content="website"'));
			}
		}
	}
	assert.equal(descriptions.size, 2 * pagesPerLanguage);
	assert.ok((await readFile(path.join(build, "soroi-ribbon.png"))).length > 0);
});

test("Pagefind publishes localized documentation search without a Go source index", async () => {
	const { languages } = JSON.parse(
		await readFile(path.join(build, "pagefind/pagefind-entry.json"), "utf8"),
	);
	assert.equal(languages.en.page_count, pagesPerLanguage);
	assert.equal(languages["zh-cn"].page_count, pagesPerLanguage);
	assert.ok((await readFile(path.join(build, "pagefind/pagefind.js"))).length > 0);
	const fragments = await Promise.all(
		(await readdir(path.join(build, "pagefind/fragment"))).map(async (file) => {
			const data = gunzipSync(await readFile(path.join(build, "pagefind/fragment", file)))
				.toString()
				.replace(/^pagefind_dcd/, "");
			return JSON.parse(data) as {
				url: string;
				content: string;
				anchors: { id: string }[];
			};
		}),
	);
	assert.equal(fragments.length, 2 * pagesPerLanguage);
	for (const fragment of fragments) {
		assert.ok(fragment.url.startsWith("/") && !fragment.url.includes("business-benchmarks"));
		assert.ok(fragment.content.length > 0);
		const url = `/soroi${fragment.url}`;
		await assertDestination(url, path.join(build, "index.html"));
		for (const { id } of fragment.anchors) {
			await assertDestination(`${url}#${encodeURIComponent(id)}`, path.join(build, "index.html"));
		}
	}
	for (const prefix of ["", "zh-CN/"]) {
		for (const chapter of chapters) {
			const slug = chapter.id === "getting-started" ? "" : `${chapter.id}/`;
			assert.ok(
				fragments.some((fragment) => fragment.url === `/${prefix}docs/${slug}`),
				`Missing ${prefix}${slug} search coverage`,
			);
		}
	}
	await assert.rejects(readFile(path.join(build, "search-index.json")), { code: "ENOENT" });
	for (const prefix of ["", "zh-CN/"]) {
		const html = await readFile(path.join(build, prefix, "docs/queries/index.html"), "utf8");
		assert.ok(html.includes("<site-search"));
		assert.ok(html.includes("data-pagefind-body"));
		assert.ok(!html.includes("search-index.json"));
	}
});

test("every page uses the single Expo-inspired theme without a theme picker", async () => {
	for (const file of await htmlFiles(build)) {
		const html = await readFile(file, "utf8");
		assert.ok(!html.includes("<starlight-theme-select"));
		assert.ok(html.includes('document.documentElement.dataset.theme = "light"'));
		assert.ok(!html.includes("getItem('starlight-theme')"));
	}
});

test("language menus link to the equivalent page in both locales without a native select", async () => {
	for (const prefix of ["", "zh-CN/"]) {
		for (const route of [
			"",
			...chapters.map((chapter) =>
				chapter.id === "getting-started" ? "docs/" : `docs/${chapter.id}/`,
			),
		]) {
			const html = await readFile(path.join(build, prefix, route, "index.html"), "utf8");
			const menus = [
				...html.matchAll(/<soroi-language-select\b[^>]*>([\s\S]*?)<\/soroi-language-select>/g),
			];
			assert.ok(menus.length > 0, `Missing language menu: ${prefix}${route}`);
			assert.ok(!html.includes("<starlight-lang-select"));
			for (const [, menu] of menus) {
				assert.ok(!menu.includes("<select"));
				assert.ok(menu.includes("<summary"));
				assert.ok(menu.includes(`href="/soroi/${route}"`));
				assert.ok(menu.includes(`href="/soroi/zh-CN/${route}"`));
				assert.equal([...menu.matchAll(/aria-current="true"/g)].length, 1);
				assert.ok(menu.includes(`lang="${prefix ? "zh-CN" : "en"}" aria-current="true"`));
			}
		}
	}
});

test("feature guides are discoverable in the sidebar and render the maintained API documentation", async () => {
	for (const locale of ["en", "zh-CN"]) {
		const prefix = locale === "en" ? "" : "zh-CN/";
		const queries = await readFile(path.join(build, prefix, "docs/queries/index.html"), "utf8");
		for (const [slug, declarations] of [
			[
				"infinite-queries",
				["InfiniteQuery", "InfiniteSnapshot", "FetchNextPage", "PageParams", "ErrQueryBusy"],
			],
			[
				"queries",
				["Queries", "QueriesWithCombine", "QueriesHandle", "QuerySpec", "HasData", "Fetching"],
			],
			[
				"query-options",
				[
					"QueryOptions",
					"QueryDefinition",
					"RefetchInterval",
					"Disable",
					"Prefetch",
					"ErrTooManyOptions",
				],
			],
			["shared-cache", ["SharedCacheOptions", "SharedStore", "InvalidateShared", "WriteConflicts"]],
			[
				"shared-invalidation",
				["WatchShared", "EnableTags", "ShareTags", "InvalidateSharedTags", "RegisteredTags"],
			],
			["query-filters", ["QueryFilter", "Predicate", "InvalidateAndWait", "Cancel", "Remove"]],
			[
				"query-tags",
				["Definition.Tags", "QueryFilter.Tags", "InvalidateAndWait", "Cancel", "Remove"],
			],
			["events", ["SubscribeEvents", "EventResultDiscarded", "Dropped()"]],
			["updates", ["Update", "ErrUpdateConflict", "ErrNoData"]],
			["mutations", ["Mutation", "SyncErr", "ErrMutationBusy", "onSuccess", "InvalidateAndWait"]],
			["invalidation", ["InvalidateAndWait", "RefetchAfterLoad", "ErrRefreshInvalidated"]],
			["execution", ["NewExecutor", "MaxConcurrent", "ErrQueueFull"]],
			["batching", ["NewBatcher", "LoadMany", "MaxBatchSize", "ErrBatchResultMissing"]],
			["performance-console", ["B/op", "benchmarks/console", "Fetch"]],
		] as const) {
			const route = `/soroi/${prefix}docs/${slug}/`;
			assert.ok(queries.includes(`href="${route}"`), `Missing ${locale} ${slug} sidebar link`);
			const guide = await readFile(path.join(build, prefix, `docs/${slug}/index.html`), "utf8");
			for (const declaration of declarations)
				assert.ok(guide.includes(declaration), `${slug} missing ${declaration}`);
			assert.ok(guide.includes(`docs/${slug}.${locale === "en" ? "en-US" : "zh-CN"}.md`));
			if (slug === "performance-console") {
				assert.ok(guide.includes('src="/soroi/soroi-benchmark-console.gif"'));
				assert.match(
					guide,
					/href="https:\/\/github.com\/Waterkyuu\/soroi\/tree\/[^" ]+\/benchmarks\/console\/"/,
				);
			}
		}
	}
});

test("both sidebars group feature guides and exclude example and command tutorials", async () => {
	const files = await htmlFiles(build);
	assert.ok(!files.some((file) => file.includes("business-benchmarks")));
	for (const file of files) {
		const html = await readFile(file, "utf8");
		assert.ok(!html.includes("business-benchmarks"), `Benchmark link remains in ${file}`);
		assert.doesNotMatch(html, /\/docs\/(?:server|wails|next|tui|mcp)\//);
		assert.doesNotMatch(html, /go (?:run|get|test) |data-language="(?:bash|sh|shell)"/);
	}
	for (const prefix of ["", "zh-CN/"]) {
		const html = await readFile(path.join(build, prefix, "docs/index.html"), "utf8");
		const navigation = html.replace(
			/<soroi-language-select\b[^>]*>[\s\S]*?<\/soroi-language-select>/g,
			"",
		);
		const sidebar = [...navigation.matchAll(/<nav\b[^>]*>([\s\S]*?)<\/nav>/g)].find((match) =>
			match[1].includes(`/soroi/${prefix}docs/queries/`),
		);
		assert.ok(sidebar);
		const links = [...sidebar[1].matchAll(/href="([^" ]+)"/g)]
			.map((match) => match[1])
			.filter((href) => href.startsWith(`/soroi/${prefix}docs/`));
		assert.equal(links.length, chapters.length);
		for (const chapter of chapters) {
			const slug = chapter.id === "getting-started" ? "" : `${chapter.id}/`;
			assert.ok(links.includes(`/soroi/${prefix}docs/${slug}`));
		}
		const groups = prefix
			? ["查询与订阅", "缓存与写入", "失效与刷新", "跨实例共享", "并发控制与可观测性"]
			: [
					"Queries & subscriptions",
					"Cache & writes",
					"Invalidation & refresh",
					"Shared cache",
					"Concurrency & observability",
				];
		for (const label of groups)
			assert.ok(sidebar[1].replaceAll("&amp;", "&").includes(label), label);
		const suffix = prefix ? "zh-CN" : "en-US";
		assert.ok(
			(await readFile(path.resolve(`../docs/business-benchmarks.${suffix}.md`), "utf8")).length > 0,
		);
	}
});

test("both homepages publish a concise throughput table without release labels or report links", async () => {
	for (const prefix of ["", "zh-CN/"]) {
		const html = await readFile(path.join(build, prefix, "index.html"), "utf8");
		assert.ok(html.includes('id="benchmarks-title"'));
		assert.ok(html.includes(prefix ? "高吞吐量" : "High throughput"));
		assert.ok(html.includes("185.4"));
		assert.ok(html.includes("278.9"));
		assert.ok(html.includes("M ops/s"));
		assert.ok(html.includes("allocs/op"));
		assert.equal([...html.matchAll(/data-benchmark-case=/g)].length, 6);
		assert.ok(!html.includes("v0.4.0-alpha.0.3"));
		assert.ok(!html.includes("b5c96bca83fb04477ed88bc868b66b8ddd575483"));
		assert.ok(!html.includes("2026-12-09-reusable-value-slot/report.md"));
		assert.ok(!html.includes(prefix ? "预览版 3" : "Preview 3"));
		assert.ok(html.includes("Apple M3 Pro"));
	}
});

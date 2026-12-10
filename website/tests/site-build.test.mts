import test from "node:test";
import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";

interface SearchRecord {
	title: string;
	url: string;
	language: string;
	content: string;
}
const build = path.resolve("build");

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
	const files = await htmlFiles(build);
	assert.equal(
		files.filter((file) => file.endsWith("index.html")).length,
		42,
		"Each language must publish one homepage and twenty guides without fallback duplicates",
	);
	for (const file of files) {
		const html = await readFile(file, "utf8");
		if (!html.includes("<article")) continue;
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
			"docs/service-integrations/",
			"docs/invalidation/",
			"docs/observability/",
			"docs/events/",
			"docs/batching/",
			"docs/updates/",
			"docs/mutations/",
			"docs/execution/",
			"docs/performance-console/",
			"docs/mcp/",
			"docs/versioning/",
		]) {
			const html = await readFile(path.join(build, prefix, route, "index.html"), "utf8");
			const title = html.match(/<title>([^<]+)<\/title>/)?.[1];
			assert.ok(title && title !== "soroi | soroi", `Missing descriptive title: ${prefix}${route}`);
			const metadata = [...html.matchAll(/<meta\b[^>]*>/g)].map((match) => match[0]);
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
				assert.ok(images[0].includes('content="https://waterkyuu.github.io/soroi/soroi.png"'));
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
	assert.equal(descriptions.size, 42);
	assert.ok((await readFile(path.join(build, "soroi.png"))).length > 0);
});

test("Go search results resolve to published sections and public source declarations", async () => {
	const index: SearchRecord[] = JSON.parse(
		await readFile(path.join(build, "search-index.json"), "utf8"),
	);
	const documents = index.filter((record) => record.url.startsWith("/soroi/"));
	assert.ok(
		documents.some((record) => record.language === "en" && record.url.startsWith("/soroi/docs/")),
	);
	assert.ok(
		documents.some(
			(record) =>
				record.language === "zh-CN" &&
				record.url.startsWith("/soroi/zh-CN/docs/") &&
				record.url.includes("#"),
		),
	);
	assert.ok(index.some((record) => record.title === "Client.Invalidate"));
	assert.ok(index.some((record) => record.title === "Client.Stats"));
	assert.ok(index.some((record) => record.title === "Client.SubscribeEvents"));
	assert.ok(index.some((record) => record.title === "EventSubscription.Dropped"));
	assert.ok(index.some((record) => record.title === "NewBatcher"));
	assert.ok(index.some((record) => record.title === "Query"));
	for (const declaration of [
		"Get",
		"GetState",
		"Client.Get",
		"Client.GetState",
		"InfiniteQuery",
		"InfiniteData",
		"PageContext",
		"InfiniteSnapshot",
		"InfiniteQueryHandle.FetchNextPage",
		"ErrQueryBusy",
		"Update",
		"ErrUpdateConflict",
		"Mutation",
		"MutationHandle.Mutate",
		"NewExecutor",
		"Executor.Stats",
		"Client.InvalidateAndWait",
		"RefreshResult",
		"ErrRefreshInvalidated",
		"ErrRefreshSuperseded",
		"QueryFilter",
		"Batcher.LoadMany",
		"SharedCache",
		"SharedStore",
		"NewSharedCache",
		"ErrTooManyOptions",
		"QueryDefinition",
		"Definition",
		"Definition.Fetch",
		"Definition.Query",
		"Definition.InvalidateShared",
		"Client.WatchShared",
		"Client.InvalidateSharedTags",
		"SharedWatcher",
		"SharedTagStore",
	]) {
		assert.ok(
			index.some((record) => record.title === declaration),
			`Missing API search entry: ${declaration}`,
		);
	}
	for (const locale of ["en", "zh-CN"]) {
		const prefix = locale === "en" ? "" : "zh-CN/";
		for (const [slug, declaration] of [
			["cache", "GetState"],
			["infinite-queries", "FetchNextPage"],
			["queries", "QueriesWithCombine"],
			["query-filters", "QueryFilter"],
			["query-options", "RefetchInterval"],
			["query-tags", "Definition.Tags"],
			["shared-cache", "InvalidateShared"],
			["shared-invalidation", "WatchShared"],
			["service-integrations", "Prometheus"],
			["updates", "ErrUpdateConflict"],
			["invalidation", "InvalidateAndWait"],
			["mutations", "SyncErr"],
			["execution", "MaxConcurrent"],
			["batching", "LoadMany"],
		]) {
			assert.ok(
				documents.some(
					(record) =>
						record.language === locale &&
						record.url.startsWith(`/soroi/${prefix}docs/${slug}/`) &&
						record.content.includes(declaration),
				),
				`Missing ${locale} ${slug} search coverage`,
			);
		}
		const route = `/soroi/${prefix}docs/events/`;
		assert.ok(
			documents.some(
				(record) =>
					record.language === locale &&
					record.url.startsWith(route) &&
					record.content.includes("SubscribeEvents"),
			),
			`Diagnostic events are missing from ${locale} search results`,
		);
		assert.ok(
			documents.some(
				(record) =>
					record.language === locale &&
					record.url.startsWith(`/soroi/${prefix}docs/batching/`) &&
					record.content.includes("NewBatcher"),
			),
			`Batch loading is missing from ${locale} search results`,
		);
		assert.ok(
			documents.some(
				(record) =>
					record.language === locale &&
					record.url.startsWith(`/soroi/${prefix}docs/performance-console/`) &&
					record.content.includes("B/op"),
			),
			`Performance console is missing from ${locale} search results`,
		);
	}
	for (const record of documents)
		await assertDestination(record.url, path.join(build, "index.html"));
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
			["service-integrations", ["OpenTelemetry", "Prometheus", "otelgrpc", "ErrQueueFull"]],
			["performance-console", ["B/op", "benchmarks/console", "Fetch"]],
		] as const) {
			const route = `/soroi/${prefix}docs/${slug}/`;
			assert.ok(queries.includes(`href="${route}"`), `Missing ${locale} ${slug} sidebar link`);
			const guide = await readFile(path.join(build, prefix, `docs/${slug}/index.html`), "utf8");
			for (const declaration of declarations) assert.ok(guide.includes(declaration));
			assert.ok(guide.includes(`docs/${slug}.${locale === "en" ? "en-US" : "zh-CN"}.md`));
			if (slug === "performance-console") {
				assert.match(
					guide,
					/href="https:\/\/github.com\/Waterkyuu\/soroi\/tree\/[^" ]+\/benchmarks\/console\/"/,
				);
			}
		}
	}
});

test("the website hides benchmark guides and places HTTP and gRPC last in both sidebars", async () => {
	const files = await htmlFiles(build);
	assert.ok(!files.some((file) => file.includes("business-benchmarks")));
	for (const file of files) {
		const html = await readFile(file, "utf8");
		assert.ok(!html.includes("business-benchmarks"), `Benchmark link remains in ${file}`);
	}
	const search = await readFile(path.join(build, "search-index.json"), "utf8");
	assert.ok(!search.includes("business-benchmarks"));
	for (const prefix of ["", "zh-CN/"]) {
		const html = await readFile(path.join(build, prefix, "docs/index.html"), "utf8");
		const sidebar = [...html.matchAll(/<nav\b[^>]*>([\s\S]*?)<\/nav>/g)].find((match) =>
			match[1].includes(`/soroi/${prefix}docs/queries/`),
		);
		assert.ok(sidebar);
		const links = [...sidebar[1].matchAll(/href="([^" ]+)"/g)]
			.map((match) => match[1])
			.filter((href) => href.startsWith(`/soroi/${prefix}docs/`));
		assert.equal(links.at(-1), `/soroi/${prefix}docs/service-integrations/`);
		const suffix = prefix ? "zh-CN" : "en-US";
		assert.ok(
			(await readFile(path.resolve(`../docs/business-benchmarks.${suffix}.md`), "utf8")).length > 0,
		);
	}
});

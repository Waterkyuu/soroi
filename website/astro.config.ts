import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import { docsUrl } from "./scripts/site.mts";
import { locales } from "./src/locales";

export default defineConfig({
	site: docsUrl.origin,
	base: docsUrl.pathname,
	trailingSlash: "always",
	outDir: "./build",
	publicDir: "../assets",
	integrations: [
		starlight({
			title: "soroi",
			description: "One client, many types. Shared cache and background refresh for Go.",
			logo: { src: "../assets/soroi-ribbon.png", alt: "soroi" },
			favicon: "/soroi-ribbon.png",
			head: [
				{
					tag: "meta",
					attrs: {
						property: "og:image",
						content: new URL("soroi-ribbon.png", docsUrl).href,
					},
				},
				{ tag: "meta", attrs: { property: "og:image:alt", content: "soroi logo" } },
				{
					tag: "meta",
					attrs: {
						name: "twitter:image",
						content: new URL("soroi-ribbon.png", docsUrl).href,
					},
				},
				{ tag: "meta", attrs: { name: "twitter:image:alt", content: "soroi logo" } },
				// The square logo fits a summary card without a landscape crop.
				{ tag: "meta", attrs: { name: "twitter:card", content: "summary" } },
			],
			locales,
			sidebar: [
				"docs",
				{
					label: "Queries & subscriptions",
					translations: { "zh-CN": "查询与订阅" },
					items: ["docs/queries", "docs/query-options", "docs/infinite-queries", "docs/batching"],
				},
				{
					label: "Cache & writes",
					translations: { "zh-CN": "缓存与写入" },
					items: ["docs/cache", "docs/updates", "docs/mutations"],
				},
				{
					label: "Invalidation & refresh",
					translations: { "zh-CN": "失效与刷新" },
					items: ["docs/invalidation", "docs/query-filters", "docs/query-tags"],
				},
				{
					label: "Shared cache",
					translations: { "zh-CN": "跨实例共享" },
					items: ["docs/shared-cache", "docs/shared-invalidation"],
				},
				{
					label: "Concurrency & observability",
					translations: { "zh-CN": "并发控制与可观测性" },
					items: [
						"docs/execution",
						"docs/observability",
						"docs/events",
						"docs/performance-console",
					],
				},
				"docs/versioning",
			],
			social: [{ icon: "github", label: "GitHub", href: "https://github.com/Waterkyuu/soroi" }],
			customCss: ["./src/css/custom.css"],
			expressiveCode: { themes: ["github-dark"], useStarlightDarkModeSwitch: false },
			components: {
				LanguageSelect: "./src/components/language-select.astro",
				ThemeProvider: "./src/components/theme-provider.astro",
				ThemeSelect: "./src/components/theme-select.astro",
				PageTitle: "./src/components/page-title.astro",
			},
		}),
	],
});

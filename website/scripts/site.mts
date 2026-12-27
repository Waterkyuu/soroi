// Both Markdown generation and Astro must use the same public mount point.
export const docsUrl = new URL(
	process.env.CF_PAGES === "1"
		? "https://soroi.waterkyuu.com/"
		: "https://waterkyuu.github.io/soroi/",
);

# soroi website design

The soroi website introduces a typed query client for Go and leads readers from
installation to maintained usage guides. Its single Expo-inspired theme uses
white surfaces, near-black typography, black primary actions, restrained blue
links, and a sky-blue atmospheric backdrop around the product demonstration.

## Reference and scope

[Expo](https://expo.dev/) is the visual reference. The supplied Expo style
snapshot defines the adopted colors, type scale, spacing, and component geometry.
The live site was checked on December 11, 2026 for its developer-tool presentation,
product demonstrations, and feature grouping. Token values below come from the
supplied reference; they are not independent measurements of Expo's live CSS.

Adapt the visual system to soroi. Use a Go code window and an explicitly labeled
example query snapshot in place of Expo's device mockups. Do not copy mobile
product imagery, commercial pricing, testimonials, adoption counts, or performance
claims. Preserve English and Chinese documentation. Use the blue
ribbon S (`assets/soroi-ribbon.png`) in the header, favicon, and sharing cards.
Keep the original Gopher (`assets/soroi-logo.png`) as the alternate mark.

## Single theme

Render one light website. Do not expose a light/dark/automatic selector, read a
saved theme preference, or follow system color-scheme changes.
`src/components/theme-provider.astro` selects light before page rendering, and
`theme-select.astro` intentionally renders no selector. CSS defines light tokens
independently of the theme attribute.

Dark code panels are fixed product surfaces within this light theme. Syntax
highlighting uses `github-dark` with Starlight theme switching disabled. The
installation command uses a bordered pale-gray panel in the hero.

## Color tokens

| Token                        | Value     | Role                                           |
| ---------------------------- | --------- | ---------------------------------------------- |
| `--color-primary`            | `#000000` | Filled primary actions                         |
| `--color-primary-active`     | `#1a1a1a` | Hovered and pressed primary actions            |
| `--color-text-link`          | `#0d74ce` | Prose links, guide links, and keyboard focus   |
| `--color-ink`                | `#171717` | Headings, body reading text, and strong labels |
| `--color-body-strong`        | `#171717` | Explicit strong text role                      |
| `--color-body`               | `#60646c` | Supporting descriptions and metadata           |
| `--color-canvas`             | `#ffffff` | Page, navigation, sidebar, and card surfaces   |
| `--color-canvas-soft`        | `#fafafa` | Closing CTA and subtle hover surfaces          |
| `--color-surface-strong`     | `#f0f0f3` | Icon tiles, badges, inline code, selected rows |
| `--color-surface-dark`       | `#171717` | Code editor shell                              |
| `--color-hairline`           | `#f0f0f3` | Quiet dividers                                 |
| `--color-hairline-strong`    | `#dcdee0` | Control and card outlines                      |
| `--color-gradient-sky-light` | `#cfe7ff` | Outer blue wash around the product             |
| `--color-gradient-sky-mid`   | `#a8c8e8` | Center of the blue wash                        |

Use white text on black actions and muted `#b0b4ba` captions on the dark editor.
Reserve `#999999` and `#cccccc` for the neutral UI scale rather than reading copy.
Do not use the former violet action palette. Keep syntax colors separate from
brand colors. Reserve blue gradients for the homepage ribbon and product showcase.

## Typography

Use `Inter, -apple-system, system-ui, "Segoe UI", "Noto Sans SC", sans-serif` for
interface text and `"JetBrains Mono", "Fira Code", ui-monospace, SFMono-Regular,
Consolas, monospace` for code and query data. Use installed fonts with platform
fallbacks; the site does not require a remote font service.

| Role                                     | Size                            | Line height | Weight  |
| ---------------------------------------- | ------------------------------- | ----------- | ------- |
| Hero                                     | `clamp(2.5rem, 4.65vw, 4.5rem)` | 1.05        | 600     |
| Section and CTA headings                 | `clamp(1.75rem, 3.5vw, 3rem)`   | 1.1         | 600     |
| Hero description                         | 1.125rem                        | 1.5         | 400     |
| Card heading                             | 1.125rem                        | 1.4         | 600     |
| Documentation body                       | 1rem                            | 1.75        | 400     |
| Section description                      | 1rem                            | Inherit     | 400     |
| Action, card description, and navigation | 0.875rem                        | 1.4–1.6     | 400–500 |
| Code and editor metadata                 | 0.8125rem                       | 1.5         | 400     |

Headings use `-0.03em` tracking, reduced to `-0.015em` for card headings. Controls,
code, and metadata use normal tracking. Balance display headings and retain
natural Chinese wrapping. Do not apply display sizes to documentation text.

## Spacing and geometry

Use a 1200px marketing content limit, a 48rem documentation reading column, and
a 16rem sidebar. Starlight owns outer gutters and mobile navigation.

- Section rhythm: 96px desktop; 64px narrow screens.
- Hero top padding: `clamp(11rem, 16vw, 16rem)` on desktop and 10rem on narrow screens.
- Component gaps: 8, 12, 16, 20, 24, 32, 40, and 48px as appropriate.
- Card padding: 24px; editor and snapshot spacing: 20–24px.
- Radii: 4px inline code and type badge, 6px sidebar items, 8px icon tiles,
  12px editor and feature cards, 16px snapshot and CTA panel, 24px showcase.
- Use pill shapes (`rounded-full`) for the introductory badge and all primary and
  secondary buttons on the homepage.
  Keep the buttons at least 40px high with 10px 18px padding.

Keep interface surfaces flat with thin borders. Restrict depth shadows to the
editor/snapshot composition. Do not add floating decoration, neon effects,
animated backgrounds, or gradients to ordinary UI cards.

## Homepage composition

1. **Header:** ribbon S beside the soroi wordmark, default Starlight search, GitHub link, and
   custom language dropdown. Use a borderless, transparent 40px trigger, a white 12px-radius
   popup with 4px gaps between items, and a pale-blue current-language row with a check mark. Preserve the
   equivalent page when switching languages. Support outside click, Escape,
   arrow keys, Home/End, and ordinary Tab navigation. Open upward in the mobile
   navigation footer to stay within the viewport.
2. **Hero:** Layer a tapered sky-blue ribbon over a soft periwinkle wave on
   a pale blue background. Keep the fine grain at a consistent scale across
   screen sizes. Draw the curves once from the left, leaving the logo and text
   stationary. Show the finished artwork immediately for reduced motion.
   Center a compact open-source badge, localized H1, short description,
   black documentation action, outlined GitHub action, and copyable install
   command. Keep actions and installation visible before the demonstration.
3. **Product showcase:** a dark code editor with a filename bar over a soft
   sky-blue gradient that fades to transparent before reaching the edges.
   A white query snapshot card sits beside the editor on wide
   screens with a 24px gap. Label the snapshot as an example; it is static
   illustrative content rather than live telemetry. Demonstrate two result types
   on the same client and a repeated read of a fresh key that hits the cache.
   Explain application-provided loaders outside the code. Show expected counts
   for successful reads. Keep real code
   selectable, copyable, and horizontally scrollable within the panel. Window
   controls must reset inherited Markdown spacing to stay on one baseline.
   Use decorative macOS-style traffic lights: 12px red (`#ff5f57`), yellow
   (`#ffbd2e`), and green (`#28c840`) circles with 8px gaps. They are window
   decoration, not functional buttons or additional brand interaction colors.
4. **Benchmarks:** use “High throughput” as the section title and go-intl's
   thin-rule table treatment. Show six rows: Get, Set, and Mixed at one key and
   1,024 keys, all with eight workers and the default policy. Keep only throughput
   and allocation count columns. Put hardware and concurrency in the caption.
   Do not show preview labels, methodology paragraphs, or source links in the UI.
   Retain the pinned source report, checksum, complete matrix validation, and
   aggregate-throughput conversion in the implementation and tests.
5. **Capabilities:** three outlined cards explain shared typed data, freshness
   and background refresh, and invalidation. Each links to its maintained guide.
6. **Documentation:** six outlined guide cards reuse chapter titles and summaries
   from the existing metadata. Each complete card is a link with a blue reading
   label. Do not maintain a second copy of guide descriptions.
7. **Closing action:** a near-white CTA panel with an organic gray dot field.
   Adapt go-intl's globe technique: repeatable seeded sampling, varying density,
   and round SVG strokes in two sizes. Keep the background rectangular; the
   reference informs the dot texture rather than adding a globe illustration.
   A soft 140px blue spotlight follows the pointer, leaving all other dots gray.
   Hide the spotlight on pointer exit and ignore touch input. Keep decorative
   layers inaccessible and transparent to pointer events. Follow the panel with
   a minimal MIT/GitHub/documentation footer.

Use `/soroi/` for English and `/soroi/zh-CN/` for Chinese. Internal calls to
action retain the current locale. Keep both locales aligned in structure,
capabilities, code, and guide destinations.

## Component behavior

| Component        | Contract                                                                      |
| ---------------- | ----------------------------------------------------------------------------- |
| Primary button   | Black with white text and `#1a1a1a` on hover or press                         |
| Secondary button | White, strong hairline border, ink text; pale hover fill                      |
| Prose/guide link | Blue; underline on hover with visible focus                                   |
| Feature card     | 24px padding, 12px radius, outlined; neutral icon tile; full-card link        |
| Guide card       | Same geometry; description above a bottom-aligned reading label               |
| Editor           | Dark shell, filename bar, code as real text; copy control remains native      |
| Snapshot         | White 16px card with result types, cache reuse, and expected read/load counts |
| Sidebar item     | 6px radius, neutral selected fill, strong current-page text                   |
| Search           | Default Starlight/Pagefind behavior and localized documentation indexes       |

## Search and content ownership

Keep `docs/` as the maintained content source. Starlight generates Pagefind
search during the production build. Preserve both locale indexes and section
links; do not restore the Go source parser or a custom React search island.
Feature/API names remain searchable where they occur in guides.

Starlight owns the search dialog, navigation, table of contents, and copy controls.
The language component overrides the native picker with styled navigation links.
Test search against the production preview because the
development server does not generate its index.

## Responsive and accessibility requirements

- At 900px and below, stack the editor and snapshot; use two-column card grids.
- At 600px and below, stack all cards and guide heading controls.
- Support 320px-wide viewports without page-level horizontal overflow.
- Keep code overflow inside the editor and install command panels.
- Use rem-based type and preserve browser text zoom.
- Provide a visible 3px blue keyboard outline with a 4px offset.
- Maintain at least 4.5:1 contrast for normal reading text.
- Preserve semantic headings, section labels, localized names, reduced motion,
  native copy controls, and non-color state labels.

## Validation

Run website lint, formatting, type checks, script tests, production build, and
published-site tests from [README.md](README.md), followed by repository checks
in the required order. Verify both locale homepages, guide links, search results,
code-copy behavior, desktop composition, and narrow-screen layout in the preview.

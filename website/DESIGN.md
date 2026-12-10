# soroi website design

The soroi website introduces a typed query client for Go and leads readers from
installation to maintained usage guides. Its single visual theme combines a
white canvas, dark typography, and Revolut-inspired cobalt-violet interactions.
The homepage and documentation use the same palette in all browser preferences.

## Design references

- [Revolut](https://www.revolut.com/): the supplied style reference establishes
  the cobalt-violet palette, confident display typography, generous spacing,
  pill buttons, and restrained rounded surfaces. The live homepage was checked
  on December 11, 2026 for its concise hero and product-led section hierarchy.
  The token values below are soroi's adopted specification, not measurements
  independently verified against Revolut's live CSS.
- `go-intl/website/src/components/Home.tsx`: the local sibling project provides
  the component composition reference: clear primary and secondary actions,
  a separate product demonstration, and a two-column documentation list with
  thin dividers. Reuse these relationships without importing its Apple palette,
  globe illustration, benchmarks, React runtime, or Tailwind dependency.

Adapt the references to a developer library. Code is the product demonstration;
financial imagery, pricing plans, and unverified performance claims have no
place in this layout. Retain the soroi name and existing logo.

## Single theme

Use one light palette. There is no light/dark/automatic selector, saved theme
preference, system color-scheme listener, or alternate dark stylesheet.
`src/components/theme-provider.astro` selects light before page rendering, and
`theme-select.astro` intentionally renders no selector. CSS also supplies the
light surface and text tokens independently of the theme attribute. Syntax
highlighting uses only `github-light`.

## Color tokens

| Token                    | Value     | Responsibility                                      |
| ------------------------ | --------- | --------------------------------------------------- |
| `--color-primary`        | `#494fdf` | Primary actions, text links, and keyboard focus     |
| `--color-primary-bright` | `#4f55f1` | Pressed primary action                              |
| `--color-primary-deep`   | `#3a40c4` | Hovered primary action and current navigation text  |
| `--color-ink`            | `#191c1f` | Headings, logo text, and strong labels              |
| `--color-body`           | `#1f2226` | Documentation body copy                             |
| `--color-mute`           | `#505a63` | Supporting descriptions and requirements            |
| `--color-canvas`         | `#ffffff` | Page, navigation, and sidebar surfaces              |
| `--color-surface-soft`   | `#f4f4f4` | Code showcase, secondary actions, and selected rows |
| `--color-hairline`       | `#e2e2e7` | Dividers and code borders                           |

Use white text on filled cobalt-violet actions. Keep gray text dark enough for
reading; `#8d969e` and `#c9c9cd` are reserved for Starlight's decorative neutral
scale. Do not assign new colors independently to each feature. Syntax tokens
retain their code-reading meaning and are separate from brand colors.

## Typography

Use `Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans SC",
sans-serif`. Inter is optional when already available; do not load a commercial
Aeonik font or add a remote font dependency. Use the same geometric hierarchy
with the platform font and a readable CJK fallback. Code uses
`ui-monospace, SFMono-Regular, Consolas, monospace`.

| Role                         | Size                         | Line height | Weight  |
| ---------------------------- | ---------------------------- | ----------- | ------- |
| Homepage hero                | `clamp(2.5rem, 6.5vw, 5rem)` | 1.05        | 500     |
| Homepage section title       | `clamp(2rem, 3.5vw, 3rem)`   | 1.15        | 500     |
| Guide row title              | 1.25rem                      | Inherit     | 500     |
| Hero description             | 1.25rem; 1.125rem on mobile  | 1.5         | 400     |
| Showcase description         | 1.125rem                     | 1.56        | 400     |
| Documentation body           | 1rem                         | 1.75        | 400     |
| Action and guide description | 1rem                         | 1.5–1.56    | 400–500 |
| Eyebrow and metadata         | 0.875rem                     | Inherit     | 400–600 |
| Code                         | 0.875rem                     | 1.5–1.6     | 400     |

Headings use `-0.02em` tracking. Balance display headings and retain natural
Chinese wrapping. Do not apply a marketing display scale to documentation.

## Spacing and geometry

Use 4, 8, 12, 16, 20, 24, 28, 32, 48, 88, and 120px for the existing component
relationships. The homepage content width is at most 1200px; documentation
retains a 48rem reading column and a 16rem sidebar. Starlight supplies the outer
responsive gutters and mobile navigation.

- Desktop hero top padding: fluid 48–120px; bottom padding: 88px.
- Section padding: 88px desktop and 48px mobile.
- Showcase padding and grid gap: 48px desktop; 24px padding and 32px gap mobile.
- Guide rows: 24px vertical padding with 48px between columns.
- Radii: 4px inline code, 8px navigation rows, 12px code panels, 20px showcase,
  and 9999px action pills.

Use flat surfaces and thin borders. Do not add decorative gradients, glowing
outlines, generic dashboard cards, floating ornaments, or heavy shadows.

## Homepage composition

1. **Shared header:** soroi logo, default Starlight search, GitHub link, and
   language selector. Preserve native keyboard and mobile navigation behavior.
2. **Hero:** a short context label, one localized H1, a two-line value statement,
   primary documentation action, secondary GitHub action, copyable installation
   command, and Go version/license/dependency requirements.
3. **Typed-query demonstration:** a soft-gray rounded band with explanation and
   a guide link on the left, and the same Go example on the right. Stack the
   explanation above the example on narrow screens. Let code scroll horizontally
   inside its own panel.
4. **Documentation:** six maintained entry points covering queries, cache,
   invalidation, shared results, mutations, and service integrations. Render
   titles and descriptions from the existing chapter metadata. Each complete
   row is a link; separate rows with hairlines instead of enclosing cards.

Keep both languages equivalent in structure, guide destinations, and claims.
Use `/soroi/` for English and `/soroi/zh-CN/` for Chinese; locale-local calls to
action must retain the current language.

## Component contracts

| Component            | Presentation and behavior                                                                                                    |
| -------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| Primary action       | Cobalt-violet pill, white text, at least 48px tall, 12px 28px padding; deeper violet on hover and bright violet when pressed |
| Secondary action     | Soft-gray pill with ink text; hairline-gray surface on hover; same geometry as primary                                       |
| Text link            | Violet, with underline on hover; retain clear link styling in prose                                                          |
| Installation command | Soft-gray 12px panel, monospace command, native copy button and overflow handling                                            |
| Code showcase        | 20px rounded soft-gray band; bordered 12px example panel; no shadow                                                          |
| Guide row            | Full-row link, top divider, violet title, muted description; visible keyboard focus                                          |
| Sidebar item         | 8px radius; soft-gray background and deep-violet text for `aria-current="page"`                                              |
| Search               | Default Starlight/Pagefind control and dialog; no custom ranking, React island, Go parser, or source declaration index       |

## Search and documentation

[Starlight's default Pagefind search](https://starlight.astro.build/guides/site-search/)
indexes rendered documentation during the production build. Preserve both locale
indexes and section destinations. Feature/API names remain searchable where
they occur in guides; Go source files are not separately indexed. Search is
validated against the production preview, since the development server does not
produce a Pagefind index.

Keep `docs/` as the maintained content source. Do not duplicate guides in the
website directory. Starlight owns the search dialog, navigation, table of
contents, code-copy controls, and language picker.

## Responsive and accessibility requirements

- At 760px and below, stack showcase and guide columns; keep hero actions wrapping.
- Support 320px-wide viewports without page-level horizontal overflow.
- Preserve browser text zoom and use rem-based text sizes.
- Provide a visible 3px violet keyboard outline with a 4px offset.
- Maintain at least 4.5:1 contrast for normal text and 3:1 for large text.
- Preserve semantic headings, section labels, localized link names, native copy
  controls, and reduced-motion preferences.
- Do not use motion, color alone, or decorative arrows to communicate actions.

## Validation

From the repository root, run the website lint, format check, type check,
script tests, production build, and published-site tests listed in
[README.md](README.md). Verify both locale homepages, guide links, search index
languages, search results, theme persistence under dark system preferences,
keyboard operation, and narrow-screen layout in the production preview.

# Icons

`internal/icons` embeds the monochrome UI icons used by GoMolView's native MyGo
UI. Each icon is parsed once at package initialization into a `*ui.SVG` and shown
with `ui.Icon` (text color) or `ui.Image` (its own colors). MyGo UI elements must
be created inside views, never at package initialization.

## Upstream source and pinned version

- **Only source:** [Lucide](https://github.com/lucide-icons/lucide), official
  repository `https://github.com/lucide-icons/lucide`. Do not mix in other icon
  sets and do not hand-draw or hand-edit icon geometry.
- **Pinned release tag:** `1.96.0`
- **Pinned upstream commit:** `92e9f3192b35c5ef10375626234e68bf29afde52`
  (tag `1.96.0` resolves directly to this commit).

| Icon | Canonical URL (tag) | Immutable raw URL (commit) | SHA-256 |
| --- | --- | --- | --- |
| `rotate-ccw.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/rotate-ccw.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/rotate-ccw.svg` | `622685386ab4017eabfde01cd74550a20b1924df233b353f73b6b155371f2afd` |

When adding or upgrading an icon, download the unmodified file from the pinned
commit URL above, verify its SHA-256 against the upstream file, and run
`go test ./internal/icons`.

## Format and naming rules

- Monochrome UI icons only: Lucide outline icons using `fill="none"` and
  `stroke="currentColor"`, so MyGo can tint them with the surrounding text color.
- Root canvas must keep `viewBox="0 0 24 24"`.
- Root `stroke-width="2"` (uniform across all icons in this package).
- File names must be kebab-case matching `^[a-z0-9]+(-[a-z0-9]+)*\.svg$` and
  stored flat directly under `svg/`.
- Brand logos and multi-color illustrations do **not** belong here. They will go
  in `internal/assets` (to be created when first needed) and be rendered with
  image components (`ui.Image`) in their own colors.

## Registration and embedding contract

- `icons.go` embeds `svg` into the private `svgFS` (`//go:embed svg`). Never
  export `svgFS` or a general-purpose SVG parser.
- Export only `*ui.SVG` values that UI code actually uses, parsed with
  `ui.MustParseSVG` during package initialization.
- The private `registry` map (`file name -> exported *ui.SVG`) is the single
  registration point. Every embedded `.svg` file must have exactly one entry,
  and every entry must refer to an existing embedded file.
- `icons_test.go` walks `svgFS` and enforces these rules together with XML root
  checks, `viewBox`/`stroke-width` checks, kebab-case names, `ui.ParseSVG`
  success, and an empty `Unsupported()` list.

## License

Lucide is distributed under the **ISC License** (and a subset of icons derived
from Feather is under the MIT License). The complete upstream license text,
including the ISC copyright and permission notice and the Feather MIT notice, is
reproduced verbatim in [`LICENSE`](./LICENSE) from commit
`92e9f3192b35c5ef10375626234e68bf29afde52`:

`https://github.com/lucide-icons/lucide/blob/92e9f3192b35c5ef10375626234e68bf29afde52/LICENSE`

`rotate-ccw.svg` is native Lucide artwork under the ISC License (it is not in
Lucide's Feather-derived icon list). Keep `LICENSE` with this package and ensure
it is included in redistributions that ship these icons.

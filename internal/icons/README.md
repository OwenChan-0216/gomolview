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
| `audio-lines.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/audio-lines.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/audio-lines.svg` | `3942b8a5d6bccc927a55f857f0d44b90e2663470cd2d569000c9b60c37578dfa` |
| `chevron-left.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/chevron-left.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/chevron-left.svg` | `83b0681aa38bf55e9d52a1e4b4cced624abe1fe7678ecafda133a574f1161d93` |
| `chevron-right.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/chevron-right.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/chevron-right.svg` | `2758143d7b2434e4aa7307dfd34405c87909ff4052f21b5f3f40d45224b4f19b` |
| `eraser.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/eraser.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/eraser.svg` | `838d4355dd49340523c38a22a2d23f1aca72ef42f8eba79f6a0c84bf6e27b929` |
| `maximize.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/maximize.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/maximize.svg` | `1f790856b0de805ab62e871609f1990b89d227d472022e57a11fde015aad4826` |
| `minimize.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/minimize.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/minimize.svg` | `7daa304bc3dccac1f100304e66a41139662cc6c0ba3eba67480d97466a9ce02b` |
| `minus.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/minus.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/minus.svg` | `a0c743ab6dbf545d8a6e19ef3874f48ede686ce68d25e231bd81f540d97b1f19` |
| `pause.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/pause.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/pause.svg` | `f122ec4ea7f5693a0b1baafa9c708b53980dc87b4aacb297c6e6f71c1a4c115c` |
| `play.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/play.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/play.svg` | `d7c34786135922a92b6896f6c2384ceeb0346afbf6041dc79982011411409833` |
| `plus.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/plus.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/plus.svg` | `7f6af73bf1ff6c4bca3f18351c8d1bdec6749c0c2530c4de5da85d520c21df17` |
| `rotate-ccw.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/rotate-ccw.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/rotate-ccw.svg` | `622685386ab4017eabfde01cd74550a20b1924df233b353f73b6b155371f2afd` |
| `focus.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/focus.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/focus.svg` | `d52fde05ccbd7bf629e05daeb8eadf824c85333aeca78e674db01493bc8b1f10` |
| `square.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/square.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/square.svg` | `bd979354f0ab184b95cecf03eedefe40c2dc65830ac6d7e60017b2b25a354acb` |
| `zoom-in.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/zoom-in.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/zoom-in.svg` | `91206ae20013e2c84f2f5d09db5a7200f11698a84fc4e857b06fab2ce7c933f1` |
| `zoom-out.svg` | `https://github.com/lucide-icons/lucide/blob/1.96.0/icons/zoom-out.svg` | `https://raw.githubusercontent.com/lucide-icons/lucide/92e9f3192b35c5ef10375626234e68bf29afde52/icons/zoom-out.svg` | `28e7849b55bb9b34cb24be83b4e8ef58f2ae164fc451fbd60e026bfb507d2921` |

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

Most icons here (`audio-lines`, `eraser`, `pause`, `play`, `rotate-ccw`, `scan`)
are native Lucide artwork under the ISC License; `chevron-left`, `chevron-right`,
`maximize`, `minimize`, `minus`, `plus`, `square`, `zoom-in`, and `zoom-out` are in
Lucide's Feather-derived icon list and are also covered by the MIT notice
reproduced in `LICENSE`. Keep `LICENSE` with this
package and ensure it is included in redistributions that ship these icons.

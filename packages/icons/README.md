# Flame icons

Use named imports. An icon inherits `currentColor` and defaults to a decorative
16px SVG. Label the control for an action and the icon itself for a standalone
image.

```tsx
import { BellOff } from "@flame/icons/react";

<button aria-label="Mute notifications"><BellOff /></button>;
<BellOff size={24} aria-label="Notifications muted" />;
```

`size` sets the square viewport in CSS pixels. Sizes below 22 use the 16px
master and larger sizes use the 24px master. Use SVG props for accessibility,
events and layout. Geometry, paint and stroke weight belong to the drawing.

Import discovery metadata from `@flame/icons/catalog` and standalone assets
from paths such as `@flame/icons/svg/16/bell-off.svg`. Product names and
action mappings belong to the consuming application.

## Add or change an icon

1. Follow the [drawing standard](DESIGN.md). Author both path-only SVGs under
   `source/16` and `source/24`. Reuse family contours and modifiers.
2. Update `catalog.mjs` for names, family relationships, categories and search
   terms. The build emits one React module with named exports, declarations,
   standalone SVGs, metadata and the preview under `dist/`.
3. From the repository root, check the package and review the result.

```sh
npm run check --workspace @flame/icons
npm run preview --workspace @flame/icons
```

Open <http://127.0.0.1:8770> or set `PORT` for another port. Compare both
masters with automatic sizing on light and dark backgrounds. Check any
changed mapping at the size used by its consumer.

# UI / UX Brief

## Direction
A quiet, technical utility: graphite canvas, soft mint accent, clear form hierarchy, concise copy. Dark default with a saved, user-controlled light/dark theme toggle; avoid decorative dashboard components. Layout centers one primary conversion task, followed by a three-step explanation.

## Interaction
- Visible labels and native URL/date inputs.
- Custom alias and expiry are optional.
- Loading, error and result states are announced through a live region.
- Short link can be copied/opened; original destination copy available. The one-time management token appears after creation; users must save it.
- Semantic landmarks, skip link, keyboard focus ring, 44px+ primary action, responsive single-column mobile form.
- Honors reduced motion. No hidden navigation or modal dependency.

## Visual tokens
Graphite `#111513`, elevated panel `#191f1c`, mint `#7de2b1`, high-contrast text `#edf3ee`, muted text `#9ba9a0`. Spacing increments approximately 8px. System font stack; no remote font dependency.

## Accessibility verification plan
Keyboard test form order and skip link; verify accessible names and status announcements. Test at 1440×900, 768×1024, and 390×844. Run automated axe scan and check contrast after implementation. Not yet verified by browser; see TASK.md.

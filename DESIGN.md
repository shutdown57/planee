# Planee interface

Planee is a bilingual workspace for planning, scheduling, and discussing project work. The project board anchors the interface. A quiet teal canvas and restrained frost identify shared navigation. Task surfaces stay opaque so titles, dates, and states stay easy to scan.

## Surfaces and typography

- Edit semantic values in `web/app/assets/css/tokens.css`. The Tailwind theme in `main.css` exposes them to existing shadcn-vue components.
- Use frost for the workspace top bar, navigation sidebar, and Help header. The solid navigation background is the default. Enable the 12px blur only with backdrop-filter support and opt out when the system requests less transparency or forced colors.
- Use recessed lanes and opaque task surfaces on Kanban. Keep charts, forms, menus, dialogs, sheets, and messages opaque. Status text stays legible without color.
- Use the interface sans stack for English and bundled Vazirmatn for Persian. Align with logical edges. Allow user-provided names and long translations to wrap. Keep focus rings visible and honor reduced motion.

## Layout and states

- Keep a shared page gutter and a centered, capped workspace measure. Use a narrower measure for prose and forms.
- Put the current project and its main action first, followed by view tabs and contextual help. Filters sit next to the work they affect. The board wraps based on the available project width. The Gantt timeline and wide documentation tables scroll in their own regions.
- Give loading, empty, failed, and ready states distinct feedback. Keep a visible way back or a retry action when useful. Preserve keyboard and touch paths for task moves and schedule changes.
- Review English LTR and Persian RTL in both themes, at narrow and wide sizes, with and without transparency.

## References

- [WCAG 2.2](https://www.w3.org/TR/WCAG22/)
- [Apple material guidance](https://developer.apple.com/design/human-interface-guidelines/materials)
- [Atlassian elevation guidance](https://atlassian.design/foundations/elevation/)
- [W3C right-to-left page guidance](https://www.w3.org/International/questions/qa-html-dir.html)
- [Nielsen Norman Group usability heuristics](https://www.nngroup.com/articles/ten-usability-heuristics/)

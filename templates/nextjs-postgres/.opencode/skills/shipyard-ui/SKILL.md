---
name: shipyard-ui
description: Design, build, or revise visible web interfaces in a Shipyard project. Use for landing pages, dashboards, forms, components, styling, and responsive or accessibility fixes.
---

# Design and verify a Shipyard interface

## Choose the right scope

- For an existing screen, inspect the current components, styles, and preview. Match its typography, spacing, and interaction patterns, and keep changes within the requested scope.
- Before coding a new screen or redesign, identify the audience and primary task. Follow `DESIGN.md` when present. Otherwise, choose one visual direction that fits the product, such as a hero built around the actual product preview. Carry that direction through the composition, type hierarchy, color, and imagery.
- Apply the name-swap test to new pages. If another product could use the same page by swapping the name and logo, make the heading, imagery, or examples specific to what users can do here.
- Keep an element-level request local. Check adjacent elements only where the edit changes their layout or behavior.

## Build the user flow

- Make the next action easy to find. Use specific labels and real product content. Clearly label sample data. Remove filler copy, decorative badges, and repeated cards that make scanning harder.
- Use existing components and tokens first. For a new design, establish a small type and spacing scale and reserve accent colors for emphasis or state. Use illustration, gradients, glass, or motion when they serve the brief. Give images and product screenshots a clear purpose.
- Use semantic controls with accessible names and visible keyboard focus. Make form errors actionable, give loading and empty states a next step where appropriate, and respect reduced motion. Keep dense content readable and usable at narrow widths.
- Connect each visible action to working behavior or clearly indicate its demo state. Keep the established framework and preview routing.

## Check the result

- When browser tools are available, inspect new screens and redesigns in the running app at phone, tablet, and desktop widths (for example, 390, 768, and 1440 px). Fix overflow, clipped or awkwardly wrapped text, unintended gaps, and hard-to-find primary actions.
- Exercise the changed interaction with keyboard and pointer where relevant. Check its important states and fix regressions within scope.
- For a targeted edit, check the adjacent layout and interactions. For a new page, exercise its primary action and fix the most visible issue before finishing.
- Run the relevant project checks. If browser verification is unavailable, report what you checked from code or build output and which visual checks remain.

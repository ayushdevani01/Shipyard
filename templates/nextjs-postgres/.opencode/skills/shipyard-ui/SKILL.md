---
name: shipyard-ui
description: Design, build, or revise visible web interfaces in a Shipyard project. Use for landing pages, dashboards, forms, components, styling, and responsive or accessibility fixes.
---

# Design and verify a Shipyard interface

## Choose the right scope

- For an existing screen, inspect the current components, styles, and preview. Match its typography, spacing, and interaction patterns unless the user asks for a redesign.
- For a new screen or redesign, read `DESIGN.md` if present. Identify the audience and primary task, then pick a visual direction that fits. Carry it through the composition, type hierarchy, color, and imagery.
- Apply the name-swap test to new pages. If another product could use the same page by swapping the name and logo, make the heading, imagery, or examples specific to what users can do here.
- Keep an element-level request local. Check adjacent elements only where the edit changes their layout or behavior.

## Build the user flow

- Make the next action easy to find. Use specific labels and real product content. Clearly label sample data. Remove filler copy, decorative badges, and repeated cards that make scanning harder.
- Use existing components and tokens first. For a new design, establish a small type and spacing scale and reserve accent colors for emphasis or state. Use illustration, gradients, glass, or motion when they serve the brief. Give images and product screenshots a clear purpose.
- Use semantic controls with accessible names and visible keyboard focus. Make form errors actionable, give loading and empty states a next step where appropriate, and respect reduced motion. Keep dense content readable and usable at narrow widths.
- Connect each visible action to working behavior or clearly indicate its demo state. Keep the established framework and preview routing.

## Check the result

- Open the running app when browser tools are available. Check one narrow phone width and one wide desktop width. Look for overflow, clipped text, awkward wrapping, and an unclear primary action.
- Exercise the changed interaction with keyboard and pointer where relevant. Check its important states and fix regressions within scope.
- For a targeted edit, check the adjacent layout and interactions. For a new page, exercise its primary action and fix the most visible issue before finishing.
- Run the relevant project checks. If browser verification is unavailable, report what you checked from code or build output and which visual checks remain.

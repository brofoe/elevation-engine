# ADR-0031: A compact workspace: folding cards, sliding panels and a check bar

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0008 and ADR-0014 (the Simulate layout), ADR-0028 (guided tour)
- Requirement: the brief's "an architect should get from opening it to a defensible design without reading docs"; the engineer's review: the platform felt cumbersome, every section should be visible when it opens, and the design and safety checks should always be in reach.

## Context

The Simulate tab showed every input at once. On a 1080p screen the left column ran to four screens: the building's numbers, the targets, the code declarations and the energy inputs were all open, so a first visitor saw the Building and Elevators cards and had to scroll to find Code & fire or Energy & cost. The live run had three rows of controls, with the seed, replay and car chips beside play and pause. The safety check was a button at the bottom of the right column, out of view after any scroll, though an architect runs it after nearly every change.

## Options considered

1. **Folding cards with a summary line, sliding side panels and a check bar (chosen).** Every side card folds to its title and one line that says what it holds ("ASME A17.1 / IBC, fire on floor 20"). The side columns slide away on wide screens. The design check and the safety check live in a bar that is always on screen. Nothing moves to another place; it only folds.
2. **An accordion (one card open at a time).** Shorter still, but opening Code & fire would close Elevators while the architect compares them, and the summaries would carry the whole state.
3. **A step-by-step wizard (building, elevators, code, results).** Good for a first visit, slow for the many small changes that follow, and it hides the live run and the results while editing.

## Decisions

- Side cards fold from their head (`app.js` `wireLayout`, `setFold`); folded, a card shows its `.card-sum`. A first visit folds Code & fire, Energy & cost and Live metrics, so every section shows on a 1080p screen; afterwards the folds are remembered (`es-folded`).
- Progressive disclosure inside cards: the Building card shows the preset; floors, floor height and population show only for a custom building ("Change floors or population" switches to it, keeping the numbers). The project name and the targets are under "Name and targets"; maintenance and usage under Energy & cost's disclosure; the fire service ways under a disclosure that says whether a way is chosen.
- The side columns slide out on screens wider than 1180 px (`setPanel`, toggles at the live run's corners, remembered in `es-left` and `es-right`); the grid animates its column widths. Narrower screens stack the cards as before.
- The live run has two rows: playback (play, step, speed, clock, restart) and what-ifs (power loss, fire recall, capture slide). The seed, replay, demand and the car chips are in a drawer under the run settings button; cars can still be clicked in the view.
- The check bar sits in the tab bar on wide screens and along the bottom on narrow ones: the design check's verdict and numbers, the safety verdict (or "Out of date" after a change), and Run safety check. Clicking a verdict opens and shows its card. Both safety buttons show the same progress.
- `reveal(el)` shows an element wherever it is folded away (its panel, its card, the details around it, the run drawer); the guided tour calls it on every target, so the tour works with any folds.

## Consequences

- The first screen shows every section and both checks; the architect opens what they need.
- Folded values are still in force; the summary line says what they are, so nothing is hidden silently.
- Two more preferences in `localStorage`. Phones keep the one-column order; the check bar takes 56 px at the bottom.
- Help that sat beside the power loss and fire recall buttons is now on the buttons themselves (hover or focus), to keep the row short.

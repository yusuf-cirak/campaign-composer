# Issue tracker: Local Markdown

The spec and tickets for this repo are committed markdown files under `docs/`. Do not use `.scratch/`.

## Conventions

- The spec is `docs/spec.md`
- Tickets are one file each at `docs/issues/<NN>-<slug>.md`, numbered from `01`, never a single combined file
- Triage state is the `Status:` line near the top of each ticket (see `triage-labels.md`). A finished ticket is `Status: done`
- Blocking tickets are listed under `## Önce bitmesi gerekenler`
- Comments and history go at the bottom of the file under `## Comments`

## When a skill says "publish to the issue tracker"

Create a new file in `docs/issues/` with the next free number.

## When a skill says "fetch the relevant ticket"

Read the file in `docs/issues/`. The user will normally pass the path or the number.

## Wayfinding operations

Used by `/wayfinder`. Kept apart from `docs/issues/`, because these tickets are decisions, not implementation work.

- **Map**: `docs/wayfinder/<effort>/map.md`
- **Child ticket**: `docs/wayfinder/<effort>/issues/NN-<slug>.md`, numbered from `01`. `Type:` is `research`, `prototype`, `grilling` or `task`. `Status:` is `open`, `claimed` or `resolved`
- **Blocking**: a `Blocked by: NN, NN` line near the top. A ticket is unblocked when every file it lists is `resolved`
- **Frontier**: open, unblocked files; first by number wins
- **Claim**: set `Status: claimed` and save before any work
- **Resolve**: append the answer under `## Answer`, set `Status: resolved`, then add a one-line gist and link to the map's Decisions so far

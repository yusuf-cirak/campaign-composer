# Domain Docs

Single-context repo.

- **`GLOSSARY.md`** (repo root): domain terms. Use these terms in tickets, code and tests; avoid the listed synonyms.
- **`DECISIONS.md`** (repo root): the final decisions only, numbered `D<n>`, each with a short reason. The case requires this file.
- **`docs/adr/`**: rejected options, why they lost, and measurements. One file per trade-off, `NNNN-slug.md`, next free number. Each file names its `D<n>`, and that decision links back. Create one only when real alternatives were weighed.

If your output contradicts a decision, say so explicitly (for example "Contradicts D20, but worth reopening because…") and ask before changing it.

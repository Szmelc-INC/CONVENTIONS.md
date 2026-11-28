# Format changelog

<!-- markdownlint-disable MD024 -->

## 1.1.0 — 2026-11-28

### Added

- Optional rule front matter keys: `requires` (directed, acyclic load prerequisites), `links` (undirected related rules), provenance keys (`sources`, `version`, `verified_at`, `owner`), and `tier` (`L0` to `L5`).
- A manifest or index that uses any 1.1 key MUST declare `format_version: "1.1"`. A collection that uses none MAY keep declaring `"1.0"`.
- Conformance fixtures for the new keys. The reference validator accepts 1.0 and 1.1 collections.

## 1.0.0 — 2026-11-26

### Added

- First normative format for rule files, trigger expressions, indexes, profiles, overlays, schemas, and adapters.
- Stable JSON schemas and a conformance fixture suite.

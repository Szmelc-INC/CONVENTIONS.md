# Conventions Format

Format 1.0 defines portable Markdown rules, a machine-readable index, profile interchange, and adapter behavior. Format 1.1 is its additive revision: optional rule keys for dependencies (`requires`, `links`), provenance (`sources`, `version`, `verified_at`, `owner`) and governance tier. The format version is independent of any adopting repository's release version.

- [Normative specification](../CONVENTIONS/SPECS/ORIGINAL/CONVENTIONS-FORMAT.md)
- [Version selector](VERSIONS.md)
- [JSON Schemas](schemas/)
- [Conformance fixtures and reference validator](tests/)
- [Interop matrix](INTEROP.md)
- [FAQ](FAQ.md)
- [Glossary](GLOSSARY.md)
- [Migration from index v1](MIGRATION-1-TO-2.md)
- [Format changelog](CHANGELOG.md)
- [Change decisions](decisions/)
- [Proposals](proposals/): target designs under review. A proposal is not normative until a decision accepts it.

![Conventions Format 1.1](https://img.shields.io/badge/Conventions%20Format-1.1-105c5c)

The schema URLs are stable for this format major version: `https://szmelc-inc.github.io/CONVENTIONS.md/SPEC/schemas/`. Use them in `$schema` fields. The schemas and examples are MIT licensed with the specification prose.

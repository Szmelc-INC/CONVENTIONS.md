# Format versions

| Format | Status | Specification | Index schema |
|---|---|---|---|
| 1.1 | Current | [Conventions Format 1.0](../CONVENTIONS/SPECS/ORIGINAL/CONVENTIONS-FORMAT.md) | [index-v2.schema.json](schemas/index-v2.schema.json) |
| 1.0 | Superseded by 1.1 (additive) | [Conventions Format 1.0](../CONVENTIONS/SPECS/ORIGINAL/CONVENTIONS-FORMAT.md) | [index-v2.schema.json](schemas/index-v2.schema.json) |

The format version describes parsing and meaning. It does not follow a repository's release number. Readers MUST reject unknown major versions and MAY ignore unknown optional fields from the same major version. 1.1 adds optional rule keys (`requires`, `links`, provenance, `tier`). One document and one schema set serve both versions.

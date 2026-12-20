---
id: conventions.packaging.arch
---
# Arch packaging
> Load when: packaging, releasing, or adding install instructions.

- Ship one `PKGBUILD`, at `./packaging/arch/PKGBUILD`, that installs: binary, shell completions, license, docs.
- `{{profile.package_registry}}` builds every PKGBUILD in the project; stable and experimental channels follow the registry's policy.
- Override the package channel with the registry's documented setting.
- Package name: the plain program name, without `-git` or `-bin`. After a rename, list the old name in `conflicts` and `replaces`.
- Version: `pkgver()` reads the last `v*` tag: `X.Y.Z` on the tag, `X.Y.Z.r<commits>.<hash>` after it.
- Packages, databases and install scripts are signed; clients use `SigLevel = Required`.
- Version moves with the release (`CONVENTIONS/GITHUB/RELEASES/VERSIONING.md`).
- Nix counterpart: `CONVENTIONS/PACKAGING/NIX.md`. Installers: `CONVENTIONS/PACKAGING/INSTALL.md`.

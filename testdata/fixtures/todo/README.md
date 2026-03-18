TODO: add real-world metadata and config samples that exercise formats not yet covered by the Phase 1 parser.

Known gaps:

- `.XComMod` variants beyond the current fixture corpus:
  - alternate metadata sections such as `[metadata]` and `[ModMetadata]`
  - `:` assignments in addition to `=`
  - optional dependency markers such as `optional:foo`, `foo?`, and `foo(optional)`
- confirmed config write targets from Linux-native installs

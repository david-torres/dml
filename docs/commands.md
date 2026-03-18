# Command Guide

This document is the command-level reference for `dml`. The README stays focused on install and the normal player workflow; this file carries the deeper CLI behavior notes.

## Top-level commands

- `dml help`: show top-level usage.
- `dml version`: print build metadata for the current binary.
- `dml detect`: resolve known XCOM 2 installs, runtimes, config roots, and mod roots.
- `dml scan [--json]`: scan the detected install and mod inventory.
- `dml profiles <subcommand>`: create, validate, list, import, edit, and delete launcher-owned profiles.
- `dml modconfig <subcommand>`: inspect and manage launcher-owned overrides for a mod's `Config/*.ini` files.
- `dml doctor --profile <path>`: inspect a profile against the current install before launch.
- `dml plan --profile <path> [--dry-run] [--json]`: generate the resolved launch/config plan.
- `dml apply --profile <path>`: apply config changes for a profile and emit a rollback manifest.
- `dml rollback --manifest <path>`: roll back a prior config apply.
- `dml launch --profile <path>`: apply config and execute the resolved command directly.
- `dml steam launch-options --profile <path>`: print a Steam launch-options wrapper for a profile.
- `dml steam wrap --profile <path> -- %command%`: internal wrapper entrypoint Steam invokes after you paste the generated launch options.
- `dml tui`: open the Bubble Tea dashboard.

## Scan

- `scan` also reads local Steam Workshop metadata from `appworkshop_268500.acf` when available to enrich known workshop titles and dependency edges.
- `scan` persists a launcher-owned workshop inventory snapshot under the XDG state dir so previously seen Workshop `modId` values remain recoverable even after files disappear.
- `scan --json` includes both `workshopCatalog[].knownMods` and `recoverableMods`.

## Profiles

Profiles are launcher-owned JSON documents stored under the XDG config dir unless you override the output path.

Useful commands:

```bash
dml profiles list
dml profiles create --name "My Profile" --game wotc --runtime proton
dml profiles import-active --name "Imported WOTC" --game wotc --runtime proton
dml profiles import-active --profile ~/.config/dml/profiles/my-wotc.json
dml profiles validate ~/.config/dml/profiles/my-wotc.json
dml profiles delete ~/.config/dml/profiles/my-wotc.json
```

`profiles import-active` can either update an existing launcher-owned profile or create a new one by reading `ActiveMods` from the live `XComModOptions.ini` plus install `DefaultModOptions.ini`, with native and Proton config roots resolved separately.

`profiles tree --mode enable` adds a mod plus its required dependency closure to a saved profile. `profiles tree --mode disable` removes a mod plus every enabled mod that transitively depends on it.

Examples:

```bash
dml profiles tree --profile ~/.config/dml/profiles/my-wotc.json --mod XCOM2RPGOverhaul --mode disable
dml profiles tree --profile ~/.config/dml/profiles/my-wotc.json --mod local.alpha --mode enable
```

Profiles may optionally declare:

```json
{
  "preferredRuntime": "proton",
  "launchPresets": ["review", "allow-console"],
  "launchArguments": ["-language=int"]
}
```

## Doctor, plan, apply, and launch

`doctor` compares a profile's enabled entries against the current scan inventory before launch and emits an actionable diagnosis summary before the raw broken-entry list, including likely culprit mods, affected mods, and suggested next steps for known runtime patterns such as Community Highlander `AddEntryStatic` failures.

`plan`, `apply`, and `launch` recursively include non-optional dependencies that are present in the current scan inventory. Dependency matching uses `modId` first and falls back to `publishedFileId`, so Workshop and manual installs can satisfy each other when metadata lines up. Missing requirements remain warnings in the plan output.

`plan --json` includes `missingDetails` for known Workshop dependencies and missing enabled Workshop mods so recovery flows can distinguish unknown missing mods from recoverable Workshop items.

Config apply and launch manage the active-mod config layers needed for the selected install plus `XComEngine.ini`. On Proton this includes the user config and the install-side mod option files so stale `ActiveMods` entries do not get reintroduced after apply. Engine writes refresh `ModRootDirs` for the selected Linux/Proton install and remove stale user `ModClassOverrides` entries before launch.

Examples:

```bash
dml doctor --profile ~/.config/dml/profiles/my-wotc.json
dml plan --profile ~/.config/dml/profiles/my-wotc.json --dry-run
dml apply --profile ~/.config/dml/profiles/my-wotc.json
dml launch --profile ~/.config/dml/profiles/my-wotc.json
dml rollback --manifest /path/to/manifest.json
```

Supported launch presets currently include `review`, `no-red-screens`, `allow-console`, `regenerate-inis`, and `skip-startup-movies`.

## Steam workflow

To let Steam keep launching XCOM 2 while `dml` applies the selected profile first:

```bash
dml steam launch-options --profile ~/.config/dml/profiles/my-wotc.json
```

Paste the emitted value into Steam's XCOM 2 launch-options field. Steam will then invoke:

```bash
dml steam wrap --profile ~/.config/dml/profiles/my-wotc.json -- %command%
```

That wrapper applies the profile config and hands control back to Steam's normal XCOM 2 command.

## Mod config overrides

`modconfig` manages launcher-owned overrides for a scanned mod's `Config/*.ini` files.

Examples:

```bash
dml modconfig list --mod local.alpha
dml modconfig show --mod local.alpha --file Config/XComGame.ini
dml modconfig save --mod local.alpha --file Config/XComGame.ini --content-file /tmp/XComGame.ini
dml modconfig apply --mod local.alpha --file Config/XComGame.ini
dml modconfig remove --mod local.alpha --file Config/XComGame.ini
dml modconfig rollback --manifest /path/to/manifest.json
```

`modconfig` can enumerate a scanned mod's `Config/*.ini` files, inspect the on-disk file alongside any launcher-owned saved override, save override content under XDG state, apply that override back to the mod file, remove it, and roll back each write via a manifest.

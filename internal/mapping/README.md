# Mapping table

The curated mapping of installed software to an installation source.
It is the only part of the project that cannot be automated, and it
decides whether `apps/manual-install.md` is useful or just contains
names without a way to get there.

The table resides as `software.yaml` next to this package and is embedded
into the binary with `go:embed`.

## Why a table when `winget export` exists?

`winget export` only returns what winget itself can map: on the
reference machine (DASOMEN, Windows 11, winget 1.29.380, as of 2026-11-19) that was
**74 of 163** programs. For the rest there are four cases, and all four
require a decision that no algorithm can make:

1. **A package exists, winget just doesn't find it.** Different name, different
   publisher, localized product. Example: "PDF24 Creator" →
   `geeksoftwareGmbH.PDF24Creator`.
2. **winget maps it wrongly.** "opencode" → `Anomaly.OpenCode.Desktop` (a
   foreign product), "Python 3.14.8" → `Python.Python.3.10`,
   "Adobe Lightroom Classic" → store app "Adobe Lightroom". The ID exists,
   but points at the wrong thing. This is the most expensive mistake the
   tool can make.
3. **No package exists, but there is a vendor page.** yEd, Ghostscript, GPSBabel,
   GeoSetter, MinimWatch. Then the link is the right answer.
4. **It does not belong on the target machine.** Drivers, printer and
   scanner software, Windows components, manufacturer bundleware.

The table is therefore **both override and fallback**.

## Structure

```yaml
schema: migration-mapping/v1
updated: 2026-11-19

entries:
  - id: map:pdf24
    match:
      names: ["PDF24 Creator 11.33.0"]
      publishers: ["Geek Software GmbH"]
    source:
      type: winget
      package: geeksoftwareGmbH.PDF24Creator
    verified:
      at: 2026-11-19
      how: "winget show --id geeksoftwareGmbH.PDF24Creator -e"
      package_version: 11.34.0
```

### `match`

| Field | Meaning |
|---|---|
| `names` | Display names from ARP/winget. Always the **exact** ARP name — both sides go through the same normalization (version, `x64`/`x86`, parentheses, trademark symbols removed) |
| `publishers` | Publisher token; prevents matches on same-named foreign products. Comparison as a substring in both directions |
| `registry_key` | optional: regex on the ARP key, for cases without a usable name |
| `winget_id` | optional: the ID that winget assigned itself — documents a **correction** |

An entry matches when the name matches and — if specified — the publisher and
`registry_key` match as well. Multiple entries may match the same program
(Avidemux 2.7 and 2.8); the first one in the file wins.

### `source`

| Type | Fields | Effect in cfgbackup |
|---|---|---|
| `winget` | `package` | line in `apps/winget-install.cmd` |
| `msstore` | `product_id` | line in `apps/manual-install.md` with a store link |
| `steam` | `app_id` | line in `apps/manual-install.md` with `steam://install/<id>` |
| `url` | `url`, `note` | line in `apps/manual-install.md` with a download link |
| `manual` | `note` | line without a link, reason as a note |
| `skip` | `note` | only in the report, with a justification |

`version_policy`, `dir_strategy` and `args` come from the earlier
migration tool. `cfgbackup` does **not** evaluate them: the winget script
installs the current version of the respective package. A fixed product line
is therefore expressed via the package ID (`EclipseAdoptium.Temurin.17.JDK`,
`Python.Python.3.14`) — not via the field.

### `verified`

Only entries with `verified` count as verified. The verification is a
`winget show --id <package> -e` plus a visual check of name, publisher and
product line — not blind trust based on a name similarity.

`package_version` is the current version at the time of verification. It is
only documented by cfgbackup, not compared.

## Priority when generating the lists

For every recorded program this order applies (see
`internal/apps/apps.go`):

1. **verified** table entry — wins even against a wrong winget ID
2. store app per `winget list` (`source=msstore`)
3. winget ID per `winget list`
4. Steam game (ARP key `Steam App <n>`)
5. MSIX/store package without a product ID → store search
6. **unverified** table entry
7. product page from ARP (`URLInfoAbout`)
8. no source → search link in the Markdown

This explains why an unverified `winget` entry is harmless: it only takes
effect when winget itself has not provided an ID. A verified entry, on the
other hand, can deliberately correct things.

## Curation rules

1. **No guessed IDs.** Every `winget` entry is checked with `winget show`.
   If the package does not exist, it is not an entry but `url` or `manual`.
2. **A wrong product line is worse than no entry.** Prefer `manual` over
   `Python.Python.3.10` for Python 3.14.
3. **No silent downgrade.** Where the major version matters, it belongs in the
   package ID.
4. **Games are `manual`, drivers are `skip`.** A game belongs on the
   target machine, but only the store client can fetch it. A driver is
   machine-bound and is brought along by the device.
5. **One entry per product, not per version.** Versions go into `match`.
6. **The table is small.** What winget already maps correctly needs no
   entry.
7. **Every exclusion needs a justification.** `skip` and `manual` without `note`
   are a validation error, not a style problem.

## Built-in rules (deliberately not table entries)

These cases are patterns, not individual cases — they belong in the code:

- ARP key `Steam App <n>` → `steam://install/<n>` (`model.SteamAppID`).
- MSIX packages (`MSIX\…`) → store link instead of a winget batch.
- Store source from `winget list` (`msstore`) → Markdown, not batch.
- System components, runtimes, redistributables, drivers, codecs, language packages →
  `internal/classify` filters them out with a justification, without a table entry.

## Maintenance

The table is production material, not an example. `go test ./internal/mapping`
validates it (schema, required fields, unique IDs, valid sources,
justification for `skip`/`manual`) and pins the number of entries. Anyone who
deletes or reclassifies a line sees that immediately in the test.

Checking an ID by hand:

```powershell
winget show --id geeksoftwareGmbH.PDF24Creator -e
```

Only when name, publisher and product line match does the entry get a
`verified` block.

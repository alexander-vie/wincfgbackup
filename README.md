# wincfgbackup

[![CI](https://github.com/alexander-vie/wincfgbackup/actions/workflows/ci.yml/badge.svg)](https://github.com/alexander-vie/wincfgbackup/actions/workflows/ci.yml)

Windows-only backup of the **user configuration** of a Windows machine,
exported by the `cfgbackup` command into a directory that drops straight into
an existing file-based backup (rclone, restic, robocopy, …).

File backups copy files — but the state that actually decides how a machine
behaves lives in the registry, in the installed software list and in download
sources that no file backup captures. Restoring files alone leaves you with a
machine that has your documents but none of your setup. `cfgbackup` turns that
state into ordinary files: they sit next to the file backup, travel with it to
the new machine, and can be restored **selectively** — one registry hive, one
program list, one file at a time.

One command produces three things:

| Result | Content |
|---|---|
| `registry/<Vendor>.reg` | registry branches from `HKEY_CURRENT_USER`, grouped by vendor |
| `apps/winget-install.cmd` | every program installable via `winget` |
| `apps/manual-install.md` | programs with download links (Store, Steam, vendor site) |

Plus `report.md` (what was detected and what was deliberately left out),
`manifest.json` and `checksums.sha256`.

Files and savegames are **not** part of it — that is what the file backup is
for. `cfgbackup` is the configuration step in front of it.

## Quick start

```powershell
cfgbackup export --out D:\Backup\cfg\DASOMEN
```

That is all. The command only reads; it writes exclusively into the target
directory.

Restore on the new machine:

1. Check and run `apps/winget-install.cmd`.
2. Work through `apps/manual-install.md` (Store/Steam/download links).
3. Double-click the required `.reg` files from `registry\`.

## Output

```
D:\Backup\cfg\DASOMEN\
├─ registry\
│  ├─ index.md               overview: file → programs, values, size
│  ├─ 7-Zip.reg
│  ├─ Google.reg
│  ├─ Valve.reg
│  ├─ user-environment.reg   HKCU\Environment (PATH etc.)
│  └─ …
├─ apps\
│  ├─ winget-install.cmd
│  ├─ manual-install.md
│  └─ programs.json          machine-readable (for scripts)
├─ report.md
├─ manifest.json
└─ checksums.sha256
```

A second run replaces `registry\` and `apps\` completely — the directory is
always a snapshot, never a pile of stale states. `--no-registry` /
`--no-apps` leaves a part out.

## Registry

- Only **`HKEY_CURRENT_USER`** is exported.
- Grouping follows the vendor branch: everything under
  `HKCU\Software\<Vendor>` ends up in one file. That is the natural unit —
  Chrome and Drive belong to Google, Photoshop and Reader to Adobe.
- Two curated user settings are backed up as well:
  `HKCU\Environment` and `HKCU\Console`.
- Deliberately **not** included: `HKCU\Software\Microsoft` (Windows, Office,
  Explorer, Store), `Classes` (file associations), `Policies`,
  `RegisteredApplications`, `Clients`, `IM Providers`, `ODBC`, `Wow6432Node`.
  These branches are managed by Windows; importing them would be risky.
- The files are ordinary `.reg` files (UTF-16LE, format 5.00). Import by
  double-click or `reg import file.reg`. Regedit **adds and overwrites**
  values, it deletes nothing.
- Value types are preserved: `REG_SZ`, `REG_EXPAND_SZ`, `REG_MULTI_SZ`,
  `REG_DWORD`, `REG_QWORD`, `REG_BINARY`, `REG_NONE`. This is locked in by a
  round-trip test using `reg.exe import`.
- `registry/index.md` shows the detected programs for every file. Groups
  without a program are usually leftovers of old installations or portable
  tools; they stay because they can be part of the configuration. With
  `--only-installed` they fall away.

## Program lists

**`apps/winget-install.cmd`** is deliberately boring and repeatable:

- checks with `winget list --id … -e` before each package whether it is
  already present
- installs exactly (`-e`) from the source `winget`
- counts errors and returns an exit code at the end
- waits for Enter at the end unless `CFGBACKUP_NO_PAUSE` is set
  (practical when embedding it in a script)

**`apps/manual-install.md`** contains the rest:

- Microsoft Store apps with Store link (product ID or search)
- Steam games with `steam://install/<id>`
- programs with download links from the ARP registry (`URLInfoAbout`) or the
  curated table
- programs without a known source get a search link, so nothing is lost

**Omitted** are system components: Windows apps, .NET runtimes, VC++
redistributables, browser engines, codecs, drivers, language packs. Every
omission is listed with its reason in `report.md`. Detection is conservative:
anything not safely attributable stays in the list.

## Options

| Flag | Meaning |
|---|---|
| `-o, --out <dir>` | target directory (default `./config-backup`) |
| `--no-registry` | do not write the registry export |
| `--no-apps` | do not write the program lists |
| `--only-installed` | skip registry groups without a detected program |

Exit code: `0` on success (including warnings), `1` on errors. Warnings (e.g.
single unreadable registry branches) appear in `report.md`.

## Integration into the file backup

`cfgbackup` is meant to run as the first step, before copying the files:

```powershell
$backup = 'W:\Backup\DASOMEN'
& "$env:LOCALAPPDATA\cfgbackup\bin\cfgbackup.exe" export --out (Join-Path $backup 'config')
if ($LASTEXITCODE -ne 0) { throw 'cfgbackup failed' }

# afterwards: run the regular file backup into $backup
```

Because the output is plain files inside the backup target, the usual file
backup tooling works unchanged: `rclone sync`, `restic backup`, `robocopy`
all carry the configuration along, and a restore can pull back only
`registry\Google.reg` or only `apps\` without touching anything else.

The tool needs no network (except `winget list` locally) and no installation —
a single EXE, no runtime, no scripts.

## Limitations

- **No files, no savegames.** That is what the file backup is for.
- **No `HKLM`.** Machine-wide settings (services, drivers, installed programs
  in the registry) are not backed up; the program lists cover the
  reinstallation.
- **No `HKCU\Software\Microsoft`.** Windows/Office/Explorer configuration
  would overwrite system state on import.
- **No passwords/tokens.** They live in application files (browser profiles,
  credential stores) and are deliberately not part of the export.
- **No automatic restore.** The `.reg` files are deliberately imported by
  hand; the winget file is the only executable part.
- **Store apps** require a Microsoft account; `winget` packages require
  network.
- **Windows only.** Registry, ARP inventory and `winget` are Windows
  technology; there is no other platform this tool makes sense on.

## Development

```powershell
pwsh -File scripts\build.ps1          # vet + test + build
pwsh -File scripts\build.ps1 -SkipTests
```

The script runs with PowerShell 7 as well as with the built-in Windows
PowerShell 5.1.

The binary ends up under `%LOCALAPPDATA%\cfgbackup\bin\cfgbackup.exe`
(not in the repo, so Controlled Folder Access does not block the build).

Layout:

```
cmd/cfgbackup        CLI (Cobra), one visible command: export
internal/capture     ARP + winget list → inventory
internal/classify    detect system components (with reason)
internal/apps        winget .cmd, manual .md, programs.json
internal/reg         type-faithful registry reader + .reg writer
internal/regbackup   grouping by vendor + index
internal/backup      orchestration, report, manifest, checksums
internal/mapping     curated table (winget IDs, URLs, omissions)
```

The tests cover the critical spots: `.reg` encoding for all types,
lossless round-trip over `reg.exe import`, grouping, system filters, the
winget script and manifest/checksums.

## License

MIT — see [LICENSE](LICENSE).

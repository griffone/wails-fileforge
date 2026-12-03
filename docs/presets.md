# Tool presets

Named tool presets are reusable option sets. They are plain configuration:
applying one updates a tool page and re-plans it, and never starts a job.

Recipes are a different feature: a recipe composes several tools into an
outcome and has its own versioned share format (`internal/recipes/user_recipes.go`).
Presets only remember the option values of one tool, so they sit between the
automatic "last used" memory and a full recipe.

## What a preset is

```json
{
  "id": "preset.1764800000000000000",
  "toolId": "tool.image.compress",
  "name": "Web 400 KB",
  "options": { "targetSizeBytes": 409600, "format": "webp" },
  "createdAt": 1764800000000
}
```

The options are the tool's own option keys, exactly as the planner reads them
(`internal/tooloptions/options.go`), not the page's UI state. That is what makes
a preset portable: the same file reproduces the same plan on another machine.

A preset never contains:

- **Inputs or outputs.** An input path and a destination are part of a request,
  not of a configuration, so `outputDir` and `outputPath` are rejected with
  `PRESET_DESTINATION_OPTION`.
- **Passwords.** `password`, `userPassword` and `ownerPassword` are rejected
  with `PRESET_PASSWORD_OPTION`, and the tools that handle a password at all
  (`tool.pdf.protect`, `tool.files.archive`, `tool.files.extract`) cannot store
  presets (`PRESET_TOOL_NOT_REMEMBERED`). The desktop hides the save control for
  those tools and for a page whose current values include a password-shaped key.

## Store

`os.UserConfigDir()/fileforge/presets.json`, written atomically through
`internal/platform/jsonstore` (write to a temp file, then rename). The payload
is versioned:

```json
{
  "version": 1,
  "presets": []
}
```

An unreadable, corrupt or unknown-version store starts empty and is logged: a
preset problem never blocks startup. A save, rename or delete is written
synchronously and rolls the in-memory catalog back when the write fails, so
memory and disk never disagree.

Presets are grouped by `toolId`. Names are unique per tool, case-insensitively;
the same name for a different tool is allowed.

## Validation

Every save, apply and import runs the same checks (`internal/presets`):

1. The tool id is present and registered in the running catalog:
   `PRESET_TOOL_REQUIRED`, `PRESET_TOOL_NOT_FOUND`.
2. The tool may be remembered at all: `PRESET_TOOL_NOT_REMEMBERED`.
3. The tool is in the option catalog and every key is one it reads:
   `PRESET_TOOL_UNKNOWN`, `PRESET_OPTION_UNKNOWN` (the message names the key and
   lists the supported ones).
4. No key is a password or a destination: `PRESET_PASSWORD_OPTION`,
   `PRESET_DESTINATION_OPTION`.
5. The name is non-empty and at most 80 characters: `PRESET_NAME_REQUIRED`,
   `PRESET_NAME_TOO_LONG`, `PRESET_NAME_CONFLICT`.

Values are **not** schema-validated. The planner is the final judge of a value,
so an out-of-range number reaches the plan with its canonical error instead of
being guessed at twice. Key validation is deliberate: a preset saved before an
option was renamed fails on apply with the offending key instead of silently
losing a setting.

## Export and import

`.ffpreset.json`:

```json
{
  "formatVersion": 1,
  "exportedAt": "2026-12-02T12:00:00Z",
  "presets": [
    { "toolId": "tool.image.compress", "name": "Web 400 KB", "options": { "format": "webp" } }
  ]
}
```

- Export writes the presets of one tool, or every preset when no tool is given.
  Exporting nothing is an error, not an empty file.
- Import validates every entry and applies the valid ones. Duplicates are
  decided by tool id plus name, case-insensitively, and are reported in
  `conflicts` with an `overwritten` flag. Without `overwrite` a duplicate is
  skipped and kept; with `overwrite` the stored preset is replaced in place.
- A corrupt file (`PRESET_IMPORT_INVALID_FILE`) and an unsupported
  `formatVersion` report issues and leave the store byte-for-byte intact.

## Desktop

`PresetBarComponent` (`frontend/src/app/components/tool-flow/preset-bar`) is
placed in the settings panel of a tool page. It lists the tool's presets,
applies the selected one, saves the current options under a new name, renames
and deletes, and exposes Export/Import through the existing system file
dialogs. Every control is a native button, select or input, so the bar is
keyboard reachable; inline name and delete rows cancel with Escape. Copy lives
in `en` and `es`.

Wired pages:

- Image → Compress (`tool.image.compress`)
- Image → Resize (`tool.image.resize`)
- Video → Convert (`tool.video.convert`)
- PDF → Optimize (`tool.pdf.optimize`)

Follow-ups, not half-wired: pages whose options are not a single object (page
selection lists, stamp geometry, PDF forms values, watermark operations, batch
rename templates) need their own option mapper before a preset bar makes sense
there. The abstained pages are the ones where "the current options" is a
structured list rather than a flat set of values.

Applying a preset maps the returned option keys back to the page's form state,
falls back to the page defaults for missing or malformed values, and re-plans
the current selection. It never submits a job. A running job keeps the request
it started with.

## CLI

```bash
fileforge-cli presets list [--tool <toolID>] [--json]
fileforge-cli presets export <path> [--tool <toolID>]
fileforge-cli presets import <path> [--overwrite]
fileforge-cli run tool <toolID> --input PATH --preset "Web 400 KB" [--option key=value]
```

`run tool --preset` resolves the preset for that tool and applies its options
first; every explicit `--option` wins. An unknown preset is a typed
`PRESET_NOT_FOUND` with exit code 2. `--preset` on `run recipe` is rejected:
a recipe stores its own options.

`presets import` prints imported, skipped, conflict and invalid entries. It
exits 2 when the file could not be read or when no entry could be applied, so a
script never mistakes a rejected import for a successful one.

## MCP

`plan_job` and `run_job` accept an optional `preset` name next to `options`. The
server resolves it for the requested tool before validating keys and paths;
explicit `options` win, and the merged values go through the same path policy
as a normal request. `plan_recipe` and `run_recipe` do not advertise the field
and reject it with `PRESET_TOOL_ONLY`.

## Tests

- `internal/presets/presets_test.go`: store round-trip, unknown tool, unknown
  key, password key, non-remembered tool, destination key, duplicate name,
  apply validation, rename/delete, export/import round-trip, duplicate
  overwrite, corrupt and unsupported-version imports leaving the store intact,
  corrupt store load.
- `cmd/fileforge-cli/presets_test.go`: list/export/import, corrupt import,
  unknown preset, and a real two-page PDF split proving a preset applies and an
  explicit `--option` wins.
- `internal/mcp/presets_test.go`: preset resolution, explicit-option
  precedence, unknown preset, recipe rejection, schema split.
- `frontend/src/app/components/tool-flow/preset-bar/preset-bar.spec.ts`:
  save, apply, rename, delete, export/import, backend error state, password
  refusal, and no password control. `image-compress.spec.ts` proves applying a
  preset updates the form and re-plans.

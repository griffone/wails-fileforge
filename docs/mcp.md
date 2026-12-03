# FileForge MCP server

FileForge ships a local [Model Context Protocol](https://modelcontextprotocol.io)
server. An MCP client such as Claude Desktop, Cursor or OpenCode can discover the
FileForge toolbox, plan a job, and run it — locally, with no cloud service and no
account.

The server is `fileforge-cli mcp serve`. It speaks MCP over stdio, so the MCP
client starts it as a child process. There is no port, no daemon and no token.

## What it can and cannot do

**Eight tools, nothing else:**

| Tool | What it does |
| --- | --- |
| `list_tools` | The FileForge catalog, filtered to granted tools: id, name, description, input and output extensions, batch support, accepted option keys |
| `plan_job` | Validate a job and return the planned output paths and warnings. Writes nothing |
| `run_job` | Plan and run a job, returning status, outputs and a canonical error. Emits progress when asked |
| `job_status` | Status, progress and outputs of a job started by `run_job` or `run_recipe` |
| `cancel_job` | Cancel a queued or running job through the engine |
| `list_recipes` | The recipe catalog |
| `plan_recipe` | Validate a recipe and return its planned outputs. Runs no step |
| `run_recipe` | Plan and run a recipe |

Deliberately **not** exposed: automation rules, file organizing, duplicate
scanning, or anything else that moves or deletes files you already have. An agent
can convert files through FileForge; it cannot reorganize your folders.

## Security model

Access has two independent gates, both stored at
`<user config dir>/fileforge/mcp.json` (on Linux `~/.config/fileforge/mcp.json`,
on Windows `%APPDATA%\fileforge\mcp.json`). The file is versioned; a version 1
file still loads and receives the default grants.

### Folder allowlist

- **An empty allowlist denies everything.** There is no default to the home
  directory or the working directory.
- **Only the terminal or the desktop Settings page can grant.** There is no MCP
  tool that adds, removes or lists permissions. If there were, an agent could ask
  for `~` and the consent model would be theatre. The Settings page edits the same
  `mcp.json` file; it never starts a server.
- **Every path is resolved.** Inputs, output directories and path-valued options
  are resolved through symlinks and must land inside an allowed root. `..` is
  resolved before comparison, and a symlink pointing outside is refused.

### Per-tool grants

The `toolGrants` block lists `allow` and `deny` entries. An entry is an exact
tool ID (`tool.pdf.merge`) or a domain prefix ending in a dot (`tool.pdf.`).
**A deny entry always wins**, even when an allow entry also matches.

Defaults when the block is absent:

```json
{
  "version": 2,
  "allowedRoots": [],
  "toolGrants": {
    "allow": ["tool.audio.", "tool.doc.", "tool.image.", "tool.pdf.", "tool.video."],
    "deny": ["tool.files.", "tool.pdf.protect"]
  }
}
```

- The five granted domains match the conversion surface the server has always
  exposed. `tool.files.*` stays denied and outside the exposed domains: the
  grant list is an **additional** gate, never a replacement for the domain gate.
- `tool.pdf.protect` is denied by default so an agent cannot encrypt a document
  with a password it chose.
- An explicitly empty grant block (`"allow": [], "deny": []`) grants no tool.
  Silence is not permission.
- A denied tool is absent from `list_tools` and `run_job` refuses it with the
  typed error `MCP_TOOL_NOT_ALLOWED`, audited as `denied`.
- Change grants from the terminal:

  ```bash
  fileforge-cli mcp allow tool.pdf.protect   # allow one denied tool
  fileforge-cli mcp deny tool.pdf.            # deny a whole domain
  fileforge-cli mcp list tools                # effective allow/deny entries
  fileforge-cli mcp deny --tool not-a-tool    # validate an explicit tool scope
  ```

- **Grants are read at startup.** Restart the MCP client after changing the
  allowlist or the tool grants; a running server keeps the grants it loaded.

### Desktop Settings

`Settings → Local MCP server` edits the same `mcp.json`:

- Add or remove an allowed folder with the native folder picker.
- Add or remove exact tool IDs and domain prefixes in the allow and deny lists.
  Removing an allow entry records a deny, and removing a deny entry records an
  allow: those are the two primitives the store exposes, and removal fails safe.
- Reset the grants to the shipped defaults. The allowed folders are kept.
- Read the config path and the exact client command, `fileforge-cli mcp serve`.

There is no daemon. Saving a change rewrites `mcp.json`; a server that is already
running keeps its loaded configuration, so restart the MCP client after every
change. The Settings page never writes the audit log and never changes how paths
are contained.

### Audit

- **Every run is audited** to `mcp_audit.log` as one JSON line:

  ```json
  {"time":"2026-11-26T15:46:34Z","tool":"tool.pdf.merge","inputCount":2,
   "outputDir":"/home/you/Documents/Exports","status":"success"}
  ```

  `status` is the terminal job status (`success`, `partial_success`, `failed`,
  `cancelled`) or the request outcome (`denied` for a path or grant denial,
  `rejected` for validation before running, `not_found`/`cancel_failed` for
  `cancel_job`). `errorCode` is present when the request failed. File contents,
  option keys and option values, prompts and passwords are never recorded.

## Setup

1. Put `fileforge-cli` somewhere your client can execute it:
   - Windows installer: `%ProgramFiles%\FileForge\FileForge Desktop\fileforge-cli.exe`
   - Linux deb/rpm/Arch: `/usr/local/bin/fileforge-cli`
   - AppImage: the CLI ships beside the `.AppImage` file; move it onto your `PATH`
2. Grant at least one folder and review the tool grants:

   ```bash
   fileforge-cli mcp allow ~/Documents/Exports
   fileforge-cli mcp list
   fileforge-cli mcp list tools
   ```

   The desktop app offers the same edits under `Settings → Local MCP server`.

3. Point your MCP client at `fileforge-cli mcp serve` (below).
4. Restart the client after changing the allowlist or the tool grants. Both are
   read when the server starts.

## Client configuration

The transport is plain stdio, so any MCP client works. The shapes below are the
common ones; check your client's documentation for the exact file location.

**Claude Desktop** (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "fileforge": {
      "command": "/home/you/.local/bin/fileforge-cli",
      "args": ["mcp", "serve"]
    }
  }
}
```

**Cursor** (`.cursor/mcp.json` in the project, or the global equivalent):

```json
{
  "mcpServers": {
    "fileforge": {
      "command": "/home/you/.local/bin/fileforge-cli",
      "args": ["mcp", "serve"]
    }
  }
}
```

**OpenCode** (`opencode.json`):

```json
{
  "mcp": {
    "servers": {
      "fileforge": {
        "type": "local",
        "command": ["/home/you/.local/bin/fileforge-cli", "mcp", "serve"]
      }
    }
  }
}
```

On Windows, use the full path with backslashes or forward slashes and the `.exe`
extension.

## Tool arguments

`plan_job` and `run_job`:

| Argument | Required | Notes |
| --- | --- | --- |
| `toolId` | yes | For example `tool.pdf.merge` |
| `inputPaths` | yes | Absolute paths, 1 to 50 per call, each inside an allowed root |
| `outputDir` | no | Must also be inside an allowed root; defaults to the input folder |
| `options` | no | Tool options; keys the tool does not accept are rejected with `TOOL_OPTION_UNKNOWN` |

`plan_recipe` and `run_recipe` take `recipeId` instead of `toolId`, with the same
`inputPaths`, `outputDir` and `options`.

`job_status` and `cancel_job` take one argument:

| Argument | Required | Notes |
| --- | --- | --- |
| `jobId` | yes | The id returned by `run_job` or `run_recipe`. Jobs live in the server process that started them |

Every tool and recipe error carries the canonical code the desktop app uses
(`VALIDATION_INVALID_INPUT`, `RUNTIME_DEP_MISSING`, `EXEC_TIMEOUT_TRANSIENT`, …),
so a client can branch on the code instead of parsing messages. MCP-specific
codes are `MCP_INPUT_LIMIT_EXCEEDED`, `MCP_TOOL_NOT_ALLOWED`,
`MCP_JOB_NOT_FOUND`, `MCP_PATH_NOT_ALLOWED` and `MCP_OUTPUT_NOT_ALLOWED`.

### Progress

A client may attach `_meta.progressToken` to a `run_job` or `run_recipe`
request. The server then emits `notifications/progress` while the job runs:

```json
{
  "jsonrpc": "2.0",
  "method": "notifications/progress",
  "params": {
    "progressToken": "abc123",
    "progress": 2,
    "total": 5,
    "message": "converted 2 of 5"
  }
}
```

`progress` increases with every notification, `total` is omitted when unknown,
and the final response is always the last line for that request. No token means
no notifications.

### Cancellation

Send `notifications/cancelled` with the in-flight request id to stop it:

```json
{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"user"}}
```

The server cancels the job through the same engine the desktop app uses, writes
no response for that request, and a cancelled job leaves no output. To stop a
job started by another request, call `cancel_job` with its `jobId` instead;
`job_status` then reports the terminal `cancelled` state.

## A worked session

```
> allow a folder
$ fileforge-cli mcp allow ~/Documents/Exports
allowed /home/you/Documents/Exports

> what can it do
→ list_tools
← [ { "id": "tool.pdf.merge", "name": "PDF Merge", "batch": false, ... }, ... ]

> plan first
→ plan_job { "toolId": "tool.pdf.merge",
             "inputPaths": ["/home/you/Documents/Exports/a.pdf",
                            "/home/you/Documents/Exports/b.pdf"],
             "outputDir": "/home/you/Documents/Exports" }
← { "success": true, "plannedOutputs": [
      { "outputPath": "/home/you/Documents/Exports/a_merged.pdf" } ] }

> then run
→ run_job { ...same arguments... }
← { "success": true, "status": "success",
    "outputs": [ { "path": "/home/you/Documents/Exports/a_merged.pdf",
                   "sizeBytes": 4792 } ] }
```

Plan before run is the intended flow: the plan shows the exact destination and
any warnings without writing a byte, and `run_job` re-plans internally before
executing, so a wrong path never becomes a half-written file.

## Limitations

- **No grants over MCP.** Change the folder allowlist or the tool grants from the
  terminal and restart the client.
- **Grants are read at startup**, not watched. A running server keeps the grants
  it loaded.
- **No durable task handle.** Progress and cancellation work while the request
  is in flight; a job that outlives the server process is reported as
  interrupted, not resumed. The spec's durable tasks extension is not adopted.
- **50 inputs per call** is a hard cap, enforced in the schema and in validation.
- **The server is the CLI**, so it needs the same runtime as the CLI. On Windows
  the binary is ~21 MB because it links libvips for the image tools.
- **The audit log grows without rotation.** It is one line per `run_*` call;
  delete it when it gets large.

## Troubleshooting

| Symptom | Cause |
| --- | --- |
| `MCP_PATH_NOT_ALLOWED` | The path is outside every allowed root. Run `fileforge-cli mcp allow <dir>` and restart the client |
| `MCP_TOOL_NOT_ALLOWED` | The tool is denied by the grant list. Run `fileforge-cli mcp allow <tool-id>` and restart the client |
| `MCP_JOB_NOT_FOUND` | The job id is unknown to this server process, or the server restarted |
| `no allowed roots are configured` | The allowlist is empty. Nothing is allowed by default |
| The client lists no tools | The command path is wrong, the client is not spawning a stdio server, or every tool is denied |
| A tool is missing from `list_tools` | Check `fileforge-cli mcp list tools`; a deny entry or an absent allow entry hides it |
| Protocol errors after a first successful call | Something is writing to stdout. Only JSON-RPC may go there; FileForge logs to stderr |
| A granted folder still denied | The path resolves elsewhere after symlinks, or the server has not been restarted |

## Related

- [CLI usage](../README.md#release-artifacts) — the same binary without MCP.
- [Release process](release.md) — how the CLI reaches the artifacts.

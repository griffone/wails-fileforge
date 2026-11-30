# Insights: local statistics, privacy and exports

Insights is the dashboard at **Insights** in the navigation rail. It answers what
this workbench produced — files, bytes, speed, reliability and estimated time
saved — from an aggregate FileForge keeps on this machine.

- **Local only:** the aggregate lives in one JSON file. Nothing is uploaded.
- **Counts, not contents:** no path, file name, thumbnail or file byte is stored.
- **Opt-out any time:** Settings → Local statistics turns recording off without
  deleting what is already there.
- **Exports on demand:** any range as JSON, or one row per tool as CSV.

## What is measured

Every terminal tool or recipe job is folded into one aggregate:

| Field | Stored as |
| --- | --- |
| Jobs | Count per status: success, failed, cancelled |
| Items | Attempts, successes, failures, cancelled items |
| Sizes | Input and output bytes read from disk at record time |
| Speed | Duration sum plus a 24-bucket log-2 duration histogram |
| Formats | `extFrom>extTo` pairs, counted per day and per tool |
| Activity | Job starts per local hour, one day per local calendar date |
| Reliability | Canonical error family plus the stable detail code |
| Context | Tool id, engine kind, lifetime totals, first-record timestamp |

Job ids are also kept in a bounded ring so the same job is never counted twice,
including across restarts. The dashboard derives ranges, streaks, hourly
distribution, space saved and previous-period deltas from that aggregate alone.

## What is never recorded

The store is written so these values cannot reach disk:

- Input and output **paths** and **file names**. Only a lowercased extension
  pair such as `png>webp` is kept.
- File **contents**, previews, thumbnails or hashes.
- Raw error messages. Only the stable detail code and its canonical family are
  kept; a message that happens to contain a path is never persisted.
- Any network identifier, account, telemetry or remote endpoint.

`internal/metrics` has a privacy test that records a job with sentinel strings in
its paths and file names, then reads the persisted JSON bytes and fails if any of
those sentinels appear. It also asserts the expected counters survived.

## The data file and its retention

The aggregate is `metrics.json` under the user config directory:

| Platform | Location |
| --- | --- |
| Linux | `~/.config/fileforge/metrics.json` |
| macOS | `~/Library/Application Support/fileforge/metrics.json` |
| Windows | `%AppData%\fileforge\metrics.json` |

If the platform config directory is unavailable, FileForge falls back to
`./.fileforge/metrics.json` next to the working directory. The exact path is
shown in Settings and in the Insights settings response.

The file is versioned JSON: `version`, `enabled`, `since`, `lifetime`, `days` and
the recent job-id ring. A malformed file is moved aside as `metrics.json.corrupt`
instead of being silently overwritten, and a newer schema version is preserved
rather than rewritten by an older build.

Retention rules:

- **400 local days** of daily buckets. Older days are dropped after their
  counters were added to lifetime totals, so all-time numbers never shrink.
- **2,000** recent job ids for idempotency.
- **200** format pairs and **200** detail codes per aggregate, with the smallest
  counts evicted first, so a long tail cannot grow the file forever.

## Turning it off and clearing it

**Settings → Local statistics → Record local statistics** writes the enabled
flag. Turning it off stops new records immediately and keeps every existing
counter. Turning it back on resumes from there.

**Clear statistics** asks for confirmation in a blocking dialog, because it is
irreversible. It deletes the aggregate and the job-id ring, keeps the enabled
flag, and refreshes the panel. It never deletes a file, an output or the job
history — those live in the trash and history stores, not here.

## Exports

Settings offers the range selector `7d`, `30d`, `90d`, `12m` or `all`, then:

- **Export JSON** writes the full dashboard payload for that range: KPI,
  previous period, delta, daily series, tool rows, reliability families and
  codes, formats, space, time saved, hours and streak.
- **Export CSV** writes one row per tool with this exact header:

```text
tool,name,jobs,items,success,failed,successRate,p50ms,p95ms,mbps,inputBytes,outputBytes,netBytes,timeSavedMinutes
```

Both formats use the native save dialog. Cancelling the dialog, or a write
error, is reported in the section instead of failing silently. The monthly and
yearly **recap** on the Insights page also exports: the share card is rendered
to PNG and saved through the same dialog.

## How percentiles are approximated

Durations are not stored individually; they are counted into log-2 buckets where
index 0 means `<1 ms` and index `k` means `2^k ms`, clamped at `2^23 ms`
(about 2.3 hours). p50 and p95 report the **upper bound of the bucket** that
contains the target rank.

That makes them coarse upper-bound estimates: a value is never understated, but
two jobs in the same bucket are indistinguishable. Treat p95 as "at most this
long", not as an exact measurement.

## Time saved is an estimate

The dashboard multiplies successful items per tool by a documented manual
baseline (minutes a person who knows the workflow needs to reproduce one item).
The **time-saved panel** opens the table with every tool, its minutes per item
and the manual equivalent it assumes. Representative rows:

| Tool | Minutes per item | Manual equivalent |
| --- | --- | --- |
| Image Convert | 0.5 | Re-save one image in another format |
| PDF Merge | 2 | Combine PDFs in a viewer and save the result |
| Video Transcribe | 15 | Listen through one clip and type its transcript |
| Audio in Video | 10 | Align an external audio track to the video by ear |

The full table, including tools with no baseline, lives in the dashboard, and
`internal/insights/baselines.go` is its source of truth.

The table is a disclosure, not a measurement. Tools without a baseline are never
guessed: their successful items are reported as "not estimated" and counted in
`itemsWithoutBaseline`. Read the total as an order of magnitude, not payroll.

## Known limits

- Daily buckets are **local calendar days**. Moving time zones can shift which
  day a job lands in; lifetime totals are unaffected.
- Daily history covers at most the last 400 days. All-time totals include
  dropped days, but the daily chart cannot show them.
- Previous-period deltas appear only when recorded history covers the whole
  previous window; otherwise the dashboard shows "no previous data" instead of
  comparing a full window with a truncated one.
- Range windows end today inclusive and never include future days.
- The aggregate is per item, not per byte of work: one very large file and one
  tiny file count as one item each.
- Throughput is derived from bytes and measured duration; it includes process
  startup, so short jobs on small files look slower than the raw codec speed.

## Related

- [Media pack](media-pack.md) — the tools whose time-saved baselines are listed.
- `internal/metrics/store.go` — the persisted schema and retention constants.
- `internal/insights/` — ranges, aggregation, recap and the baseline table.

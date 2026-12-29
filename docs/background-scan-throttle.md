# Background scan throttle

You normally do not need to change anything here. A copy starts at once and counts its files in the background; if the counting slows the copy down, `pc` slows the counting.

To turn the throttle off:

```toml
[jobs]
scan_adaptive_throttle = false
```

Do this only if totals update slowly and the transfer does not benefit.

## What the numbers mean

| You see | Meaning |
|---|---|
| `(estimated)` | The total comes from sizes `pc` already knew. The exact total replaces it. |
| `(scanning…)` | Files are still being counted, so the total can grow. |
| `(size unknown)` | A waiting move that has not been counted yet. |
| `8m40s+` | At least this long: the size of this job or one before it is not known. |

The ETA of a queued job includes the jobs before it.

A move first renames what it can, which is instant. Only what must be copied to another device is counted, and no source is deleted before the count is done.

## How it works

Counting reads directories while the copy reads and writes files. On a mechanical disk they compete. Every few seconds `pc` pauses the counting briefly and measures the transfer. If the transfer gets faster, it slows the counting; if not, it lets the counting speed up again. The copy itself is never slowed.

Both also rest briefly at intervals, so that a large scan does not make `pc` slow to respond (`scan_yield_work_ms`, `scan_yield_interval_ms`).

## Disk usage during jobs

Sizes you ask for are always calculated, but more gently while a job uses the same disk. Automatic size updates wait and pause until the job ends.

See [`[jobs]`](config.md#jobs) for all settings.

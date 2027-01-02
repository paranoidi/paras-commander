# Jobs

Copy, move, delete and other file operations run as background jobs, so you can keep working. Press `M-j` to see them. When a job needs an answer, press `C-q`.

The menu bar shows the progress of the running job, its speed and the time left for the whole queue. Your terminal tab can show progress too; see [Program status](program-status.md).

| To | Read |
|---|---|
| Answer "file exists" | [File conflicts](#file-conflicts) |
| Reverse a copy, move or rename | [Undoing a job](#undoing-a-job) |
| Run a failed job again | [Retry](#retry) |
| Slow a transfer down | [Transfer rate limit](#transfer-rate-limit) |
| Find what failed | [Operations panel](#operations-panel) |
| Understand why a job waits | [Run order](#run-order) |

## Jobs in the menu bar

From left to right:

| Part | Shows |
|---|---|
| Grey counts | Completed, queued and scanning jobs, and jobs being canceled |
| Colored counts | Jobs that need you: failed, waiting for an answer, or paused |
| Running count | Jobs running now |
| Speed | Transfer speed; not shown for deletes |
| Bar | Progress of the running job |
| Time | Time left until every job is done. `+` means at least this long, because some sizes are not known yet |

In a narrow terminal the time is hidden first, then the speed, then the bar.

## Jobs view

`M-j` (leader `j`, or Display -> Jobs) opens it, and so does a click on the count of failed or paused jobs in the menu bar. The queue is on the left, with details of the selected job on the right and its operations below. A job that waits for an answer is selected first.

| Key | Does |
|---|---|
| `C-c` | Cancel now |
| `C-s` | Soft stop: finish the current file, then stop |
| `C-p` | Pause a queued job |
| `C-r` | Resume a paused job, or [retry](#retry) a failed or canceled one |
| `C-↑` / `C-↓` | Move the job in the queue |
| `C-→` / `C-←` | Show / hide the sources of a job with several items |
| `F8` | Clear finished jobs |
| `Tab` | Next panel |
| `Enter` | Maximize the Operations, Messages or Output panel; again to restore |
| `C-Space` | Move Operations to the right or the bottom |
| `Left`, `Esc` | Back to the files |

The footer shows only the keys that apply to the selected job. In the `:` menu, entries that do not apply are dimmed.

Canceling can take a moment, shown as `canceling`. After a soft stop, finished files are kept; a move to another device also removes the sources of those files.

To queue a transfer without starting it, choose Advanced and **Add paused** in the [copy or move dialog](fileoperations.md#copy-and-move), and start it later with `C-r`.

## File conflicts

A job waits when the destination already exists. Press `C-q` or `M-q` (leader `a`), or click the count of waiting jobs in the menu bar, to answer from anywhere. You can also answer in the jobs view. After you answer, the next waiting job opens.

| Button | Key | Effect |
|---|---|---|
| Overwrite | `M-o` | Replace this file |
| Overwrite All | `M-a` | Replace this and all later ones |
| Skip | `M-s` | Keep the existing file |
| Skip All | `M-k` | Keep this and all later ones |
| Delete source | `M-e` | Move only: keep the existing file, **delete** the one being moved |
| Advanced... | `M-d` | Set [conflict rules](#conflict-rules) |
| Cancel | `M-c` | Stop the job |
| Postpone | `M-p` | Decide later |

- **A file against a directory** offers Rename (`M-r`), Rename All (`M-a`), Skip, Skip All and Cancel. Neither replaces the other.
- **A full disk** offers Retry (`M-r`) and Abort (`M-b`).
- **Permission denied** offers to continue [as root](elevation.md).

### Conflict rules

Rules decide by age, size and content, so you do not have to answer each time. Choose an action for each condition:

| Rows | Conditions, about the destination file |
|---|---|
| Time | Newer, older, same (to the second) |
| Size | Smaller, larger, same |
| Verify | Same or different content, with **Compare files** (`M-f`) ticked |

| Action | Effect |
|---|---|
| Ask | No rule here |
| Overwrite, Skip | As above |
| Keep both | Save the new file as `name (1).ext` |
| Delete source | Verify rows only, move only |

`pc` uses the first row that decides, in this order: Verify, Time, Size. If none does, it asks. A size choice that a time rule would contradict is grayed out.

With **Compare files**:

- **Differ** starts as **Rules**, which leaves the decision to the time and size rows.
- **Same** set to Ask always asks, without trying the other rows.
- Links always count as different.
- It is not available when extracting archives.

**Apply to all conflicts** (`M-a`, on) uses the rules for the whole job. `M-o` accepts, and `Esc` goes back.

## Undoing a job

Select a finished copy, move, rename or mass rename and choose **Jobs → Undo job**. Undo runs as its own job, and never touches what you changed since:

- **Copy:** removes the copied files, if their size and time are unchanged, and directories that are empty.
- **Move and rename:** moves items back, unless the old name is taken again.

Items that could not be reversed are listed as failed in the undo job.

You cannot undo:

- a delete, extract, flatten or unflatten
- a job that overwrote a file or used Delete source
- a move to another device that kept both files under a new name
- anything after you quit `pc`

A canceled or failed copy can be undone for the part it wrote.

## Retry

A failed or canceled job stays in the list. Select it and press `C-r` to run it again. A copy that only skipped some items runs just those. Otherwise files that are already transferred count as [conflicts](#file-conflicts).

**A copy continues past items it cannot read**, such as sockets or vanished files, and ends as failed with `N item(s) failed`. Destination errors, such as a full disk, stop it. A move stops at the first problem.

## Operations panel

It lists every item the job has processed, newest first:

- **Green:** done.
- **Yellow:** skipped, with the reason, such as `exists` or `identical`.
- **Red:** failed, with the reason.

To see only the failures, focus the panel with `Tab`, press `F3` and tick **Failed**. Type to filter by name. `S-F3` clears both filters.

The panel follows new rows until you scroll away; `Home` returns to the newest. The Details panel shows the totals on the `Files:` line, which counts files and not directories.

Other panels appear when needed:

- **Messages:** warnings, such as permissions that could not be kept. **Jobs -> Copy message** copies one.
- **Output:** what the tool prints while [extracting an archive](archives.md#extract).
- **Results:** some jobs leave a report, such as [fileindex differences](fileindex.md#report-differences). Choose **Jobs -> Show results** to open it.

## Transfer rate limit

With the queue focused:

| Key | Does |
|---|---|
| `+` | Raise by 10 MB/s |
| `-` | Lower by 10 MB/s, down to 10 MB/s |
| `C-u` | Remove the limit |

The first press starts near the current speed. The limit covers all transfers together and lasts until you quit. The queue's border shows it.

With the Details panel focused, `+` and `-` change how fast the speed graph moves.

## Run order

- Copies, extracts and moves to another device run one at a time.
- Deletes and moves within a filesystem start at once.
- One rsync job runs at a time, beside other jobs.
- **Tasks**, such as a [fileindex](fileindex.md) scan, run beside transfers, one of each kind. You can cancel them but not pause or retry them.

A job waits for an earlier job that uses the same files, even a paused one. The Details panel says so, for example `Waiting for: paused copy of photos`. Resume or cancel that job to continue. Moving a job in the queue does not change this. Paths reached through links are not recognized as the same place.

`(estimated)` marks a total that is still being counted, and an ETA with `+` is a minimum. See [Background scan throttle](background-scan-throttle.md).

## Marks in the file list

| Mark | Meaning |
|---|---|
| Job icon, green / yellow / red | Being written / being read / waiting for your answer |
| Clock | Queued |
| Red move or delete icon | Will be moved or deleted |

A panel inside a job's destination shows the job icon in its bottom right corner.

## Settings

[`[jobs]`](config.md#jobs) sets the layout (`operations_layout`), order (`operations_order`) and how often the list updates (`operations_refresh_interval_ms`).

A job keeps its newest 50,000 rows in memory (`operations_memory_rows`) and the rest in `~/.cache/pc/jobs/`, readable only by you. The files are deleted when you clear the job or quit.

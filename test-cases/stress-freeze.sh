#!/usr/bin/env bash
# Stress test for the freeze seen during file operations with [fileindex] auto_scan on.
#
# Drives the real pc binary in a private tmux server, in an isolated HOME, with a fresh
# fileindex database and `auto_scan = true`, `start_browse_with = true`. Each cycle does two
# move operations the way a user does them:
#
#   1. In root X: select every file (Select group "*.*"), F7, "and move selected" into X/sNNNN.
#   2. Navigate into X/sNNNN, select every file, F6 to root Y.
#   3. Answer Yes to "Delete empty leftover dir?": pc deletes X/sNNNN and the panel goes up to X.
#   X and Y then swap roles. Each root holds keep/, so pc never offers to delete a root, and
#   nothing is removed outside pc (a directory removed outside pc stays a ghost row in the
#   index until a scan prunes it, and moving a ghost row is refused).
#
# Before each cycle CHURN files of X get new content (outside pc), so the panel sees X differ
# from the index and auto_scan queues a scan that hashes while the move runs.
#
# Every step waits for its dialog or panel title on screen, and every move waits for the files
# on disk. A step whose screen never appears is checked with a probe (Esc, then open
# "Navigate to"): if pc answers, the harness lost sync with the screen (logged, recovered); if it
# does not answer, pc is frozen: the screen is saved, pc gets SIGQUIT, and its goroutine dump
# (GOTRACEBACK=all on stderr) is saved next to it. Then the run stops (ON_FREEZE=stop) or
# restarts pc and goes on (ON_FREEZE=restart).
#
# Usage: test-cases/stress-freeze.sh
#
# Settings (environment):
#   OPS=1000            move operations to run (two per cycle)
#   SMALL=300           small files, ~300 kB each (250-350 kB)
#   LARGE=100           large files, 1-3 MiB each
#   CHURN=10            files rewritten before each cycle (0: none)
#   WORKDIR=${TMPDIR:-/tmp}/pc-stress-freeze
#                       data, isolated HOME and results (kept between runs; data is reused
#                       when SMALL/LARGE match)
#   ROOT_B=             second root (default WORKDIR/data/b); put it on another filesystem to
#                       make the F6 move copy + delete instead of rename
#   INDEX_DB=           an existing index.sqlite to start from (copied, never touched), e.g. a
#                       copy of a large real index; the data roots are scanned into the copy
#   PC_BIN=             pc binary (default: the repo's ./pc, built if missing)
#   PC_CONFIG=          config.toml to use as-is instead of the generated one; it must set
#                       [ui] show_welcome = false and keep the default keys
#   UI_TIMEOUT=20       seconds a dialog or panel title may take to appear
#   OP_TIMEOUT=180      seconds a move may take on disk
#   PROBE_TIMEOUT=15    seconds pc gets to answer the probe before it counts as frozen
#   ON_FREEZE=stop      stop | restart
#   MAX_DESYNC=10       stop after this many screen desyncs
#   PAUSE=0             seconds to sleep between cycles
#   ATTACH=0            1: print the tmux attach command and wait for Enter before starting
#
# Results: WORKDIR/results/<timestamp>/ holds ops.log (one line per operation with timings),
# summary.txt, and one directory per incident: freeze-N/, desync-N/ or exit-N/. Each holds
# screen-at-timeout.txt (before the probe), screen.txt (after it), where.txt and disk.txt; a
# freeze adds goroutines.txt, threads.txt and proc-status.txt, a desync jobs-view.txt and
# messages-view.txt, an exit stderr.txt. Watch the run live with the `tmux -L ... attach`
# command it prints.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "${SCRIPT_DIR}/.." && pwd)"

OPS="${OPS:-1000}"
SMALL="${SMALL:-300}"
LARGE="${LARGE:-100}"
CHURN="${CHURN:-10}"
WORKDIR="${WORKDIR:-${TMPDIR:-/tmp}/pc-stress-freeze}"
UI_TIMEOUT="${UI_TIMEOUT:-20}"
OP_TIMEOUT="${OP_TIMEOUT:-180}"
PROBE_TIMEOUT="${PROBE_TIMEOUT:-15}"
ON_FREEZE="${ON_FREEZE:-stop}"
MAX_DESYNC="${MAX_DESYNC:-10}"
PAUSE="${PAUSE:-0}"
ATTACH="${ATTACH:-0}"
PC_BIN="${PC_BIN:-${REPO}/pc}"

mkdir -p "${WORKDIR}"
WORKDIR="$(cd "${WORKDIR}" && pwd -P)"
DATA="${WORKDIR}/data"
ROOT_A="${DATA}/a"
ROOT_B="${ROOT_B:-${DATA}/b}"
SANDBOX="${WORKDIR}/home"
BIN="${WORKDIR}/bin"
RESULTS="${WORKDIR}/results/$(date +%Y%m%d-%H%M%S)"
mkdir -p "${ROOT_A}" "${ROOT_B}" "${BIN}" "${RESULTS}"
ROOT_B="$(cd "${ROOT_B}" && pwd -P)"
LOG="${RESULTS}/ops.log"

SOCK="pc-stress-$$"
TM=(tmux -L "${SOCK}")
SESSION=pc

log() { printf '%s %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "${LOG}"; }
die() { log "error: $*"; exit 1; }
now_ms() { date +%s%3N; }

# --- binaries ----------------------------------------------------------------------------------

if [[ ! -x "${PC_BIN}" ]]; then
	echo "building pc" >&2
	(cd "${REPO}" && CGO_ENABLED=0 go build -ldflags="-s -w" -o pc ./cmd/pc)
	PC_BIN="${REPO}/pc"
fi
# go.mod pins the fileindex library; its CLI's own dependencies are not in pc's go.sum, so the
# command is installed as package@version.
FI_VERSION="$(cd "${REPO}" && go list -m -f '{{.Version}}' github.com/paranoidi/fileindex)"
if [[ ! -x "${BIN}/fileindex" || "$(cat "${BIN}/fileindex.version" 2>/dev/null)" != "${FI_VERSION}" ]]; then
	echo "installing fileindex ${FI_VERSION}" >&2
	GOBIN="${BIN}" CGO_ENABLED=0 go install "github.com/paranoidi/fileindex/cmd/fileindex@${FI_VERSION}"
	echo "${FI_VERSION}" >"${BIN}/fileindex.version"
fi
command -v tmux >/dev/null || die "tmux is required"

# --- isolated environment ----------------------------------------------------------------------

rm -rf "${SANDBOX}"
mkdir -p "${SANDBOX}/.config/pc" "${SANDBOX}/.config/fileindex" "${SANDBOX}/.cache" \
	"${SANDBOX}/.local/share" "${SANDBOX}/.local/state"
DB="${SANDBOX}/index.sqlite"
export HOME="${SANDBOX}"
export XDG_CONFIG_HOME="${SANDBOX}/.config" XDG_CACHE_HOME="${SANDBOX}/.cache"
export XDG_DATA_HOME="${SANDBOX}/.local/share" XDG_STATE_HOME="${SANDBOX}/.local/state"
export FILEINDEX_DATABASE_PATH="${DB}"
export FILEINDEX_SCANNING_FILES='*'
export FILEINDEX_SCANNING_EXCLUDE_DIRS='.git,.cache,node_modules,__pycache__'
export FILEINDEX_SCANNING_EXCLUDE_FILES='.DS_Store,Thumbs.db'
export GOTRACEBACK=all
export SHELL=/bin/bash # tmux runs the pane command with $SHELL; a fish SHELL breaks it

if [[ -n "${PC_CONFIG:-}" ]]; then
	cp "${PC_CONFIG}" "${SANDBOX}/.config/pc/config.toml"
else
	cat >"${SANDBOX}/.config/pc/config.toml" <<EOF
[ui]
show_welcome = false

[fileindex]
database = "${DB}"
auto_scan = true
start_browse_with = true
EOF
fi

# --- test data ---------------------------------------------------------------------------------

WORDS=(amber anchor arrow autumn badge banner barrel basket beacon blossom bramble breeze
	bridge bucket cactus candle canyon carpet castle cedar chalk cherry cinder clover cobalt
	comet copper coral cottage crater crystal dagger dawn delta desert dolphin dragon ember
	falcon feather fern ferry fiddle flint forest fountain garnet glacier granite gravel
	harbor harvest hazel heron hollow horizon island ivory jasper juniper kettle lagoon
	lantern ledger lemon lilac linen lotus maple marble meadow meteor mirror mosaic nectar
	needle nickel oasis ocean olive onyx orchard otter paddle pebble pepper pillar pine
	planet plume prairie quartz quill rabbit raven reef ribbon river saddle sapphire shadow
	shell silver sparrow spruce summit thimble thistle thunder timber topaz tulip valley
	velvet violet walnut willow window winter yarrow zephyr)
EXTS=(jpg png mkv mp4 pdf txt zip flac tar doc)

# name prints a random file name of 2-4 words, like a real one of similar length.
name() {
	local n=$((2 + RANDOM % 3)) out="" i
	for ((i = 0; i < n; i++)); do
		out+="${out:+_}${WORDS[RANDOM % ${#WORDS[@]}]}"
	done
	printf '%s_%04d.%s' "${out}" "$1" "${EXTS[RANDOM % ${#EXTS[@]}]}"
}

# fill FILE BYTES writes random content.
fill() { head -c "$2" /dev/urandom >"$1"; }
small_size() { echo $((250000 + RANDOM * 3 % 100000)); }
large_size() { echo $((1048576 + (RANDOM * 64 + RANDOM % 64) % 2097152)); }

# Every data file, wherever an earlier (possibly aborted) run left it, goes back to ROOT_A.
gather() {
	find "${ROOT_A}" -mindepth 2 -type f -not -path '*/keep/*' -exec mv -t "${ROOT_A}" {} + 2>/dev/null || true
	find "${ROOT_B}" -type f -not -path '*/keep/*' -exec mv -t "${ROOT_A}" {} + 2>/dev/null || true
	find "${ROOT_A}" "${ROOT_B}" -mindepth 1 -type d -empty -not -name keep -delete 2>/dev/null || true
	local root
	for root in "${ROOT_A}" "${ROOT_B}"; do
		mkdir -p "${root}/keep"
		[[ -f "${root}/keep/anchor" ]] || echo "keeps the root non-empty" >"${root}/keep/anchor"
	done
}

SPEC="${SMALL} ${LARGE}"
gather
if [[ "$(cat "${DATA}/spec" 2>/dev/null)" != "${SPEC}" ]]; then
	echo "generating ${SMALL} small and ${LARGE} large files in ${ROOT_A}" >&2
	find "${ROOT_A}" -mindepth 1 -delete
	for ((i = 0; i < SMALL; i++)); do fill "${ROOT_A}/$(name "${i}")" "$(small_size)"; done
	for ((i = 0; i < LARGE; i++)); do fill "${ROOT_A}/$(name $((SMALL + i)))" "$(large_size)"; done
	echo "${SPEC}" >"${DATA}/spec"
	gather # puts keep/ back
fi
TOTAL=$((SMALL + LARGE))
count() { find "$1" -maxdepth 1 -type f 2>/dev/null | wc -l; }
[[ "$(count "${ROOT_A}")" -eq "${TOTAL}" ]] || die "expected ${TOTAL} files in ${ROOT_A}"

# --- index -------------------------------------------------------------------------------------

if [[ -n "${INDEX_DB:-}" ]]; then
	echo "copying ${INDEX_DB}" >&2
	cp "${INDEX_DB}" "${DB}"
fi
echo "indexing the data roots" >&2
(cd "${SANDBOX}" && "${BIN}/fileindex" init --non-interactive &&
	"${BIN}/fileindex" scan "${ROOT_A}" "${ROOT_B}") >"${RESULTS}/fileindex-scan.txt" 2>&1 ||
	die "fileindex scan failed; see ${RESULTS}/fileindex-scan.txt"

# --- tmux driving ------------------------------------------------------------------------------

screen() { "${TM[@]}" capture-pane -p -t "${SESSION}" 2>/dev/null || true; }
keys() { "${TM[@]}" send-keys -t "${SESSION}" "$@"; }
text() { "${TM[@]}" send-keys -t "${SESSION}" -l "$1"; }
pc_pid() { "${TM[@]}" display -p -t "${SESSION}" '#{pane_pid}' 2>/dev/null || true; }
pc_alive() {
	local pid
	pid="$(pc_pid)"
	[[ -n "${pid}" ]] && kill -0 "${pid}" 2>/dev/null
}

# left_title prints the left panel's title row (its first box line).
left_title() { screen | grep -m1 '^┌' | sed 's/┐┌.*//'; }

# wait_for DESC CMD...: polls CMD until it succeeds; on timeout it hands over to the freeze check.
# Sets WAITED_MS.
wait_for() {
	local desc="$1" timeout="$2"
	shift 2
	local start end
	start="$(now_ms)"
	end=$((start + timeout * 1000))
	while :; do
		if "$@"; then
			WAITED_MS=$(($(now_ms) - start))
			return 0
		fi
		if (($(now_ms) > end)); then
			STUCK_AT="${desc}"
			return 1
		fi
		sleep 0.1
	done
}
on_screen() { screen | grep -qF -- "$1"; }
off_screen() { ! screen | grep -qF -- "$1"; }
left_at() { left_title | grep -qF -- " $1 ─"; }
gone() { [[ ! -e "$1" ]]; }
files_in() { [[ "$(count "$1")" -eq "$2" ]]; }

start_pc() {
	"${TM[@]}" kill-server 2>/dev/null || true
	PC_STDERR="${RESULTS}/pc-stderr-$(date +%H%M%S).txt"
	"${TM[@]}" -f /dev/null new-session -d -s "${SESSION}" -x 200 -y 50 \
		"cd '${ROOT_A}' && exec '${PC_BIN}' '${ROOT_A}' '${ROOT_B}' 2>'${PC_STDERR}'"
	"${TM[@]}" set -g escape-time 0
	"${TM[@]}" set -g remain-on-exit on
	wait_for "startup" "${UI_TIMEOUT}" left_at "${ROOT_A}" || die "pc did not start; see ${PC_STDERR}"
}

INCIDENTS=0
DESYNCS=0
FREEZES=0

# incident KIND: saves the screen and pc state into a numbered directory, INCIDENT_DIR.
incident() {
	INCIDENTS=$((INCIDENTS + 1))
	INCIDENT_DIR="${RESULTS}/$1-${INCIDENTS}"
	local dir="${INCIDENT_DIR}"
	mkdir -p "${dir}"
	mv "${RESULTS}/stuck-screen.txt" "${dir}/screen-at-timeout.txt" 2>/dev/null || true
	screen >"${dir}/screen.txt"
	"${TM[@]}" capture-pane -e -p -t "${SESSION}" >"${dir}/screen-ansi.txt" 2>/dev/null || true
	printf 'op %d, cycle %d, step: %s\n' "${OPNUM}" "${CYCLE}" "${STUCK_AT}" >"${dir}/where.txt"
	ls -laR "${X}" "${Y}" >"${dir}/disk.txt" 2>&1 || true
}

# views DIR saves the Jobs and Messages views of a pc that answers keys.
views() {
	keys M-j
	sleep 1
	screen >"$1/jobs-view.txt"
	keys Escape
	sleep 0.5
	keys M-l
	sleep 1
	screen >"$1/messages-view.txt"
	keys Escape
	sleep 0.5
}

# probe: does pc answer keys? Esc closes whatever is open; "/" must open Navigate to.
probe() {
	keys Escape
	sleep 0.3
	keys Escape
	sleep 0.3
	keys /
	if wait_for "probe" "${PROBE_TIMEOUT}" on_screen "Navigate to"; then
		keys Escape
		sleep 0.3
		return 0
	fi
	return 1
}

# stuck: a step timed out. Returns 0 to continue with the next cycle, exits on a freeze with
# ON_FREEZE=stop.
stuck() {
	log "op ${OPNUM}: timed out waiting for ${STUCK_AT}"
	screen >"${RESULTS}/stuck-screen.txt" # before the probe's Esc changes it
	if ! pc_alive; then
		local dir
		incident exit
		dir="${INCIDENT_DIR}"
		cp "${PC_STDERR}" "${dir}/stderr.txt" 2>/dev/null || true
		log "pc EXITED; details in ${dir}"
		FREEZES=$((FREEZES + 1))
		finish 1
	fi
	if probe; then
		local dir
		incident desync
		dir="${INCIDENT_DIR}"
		views "${dir}"
		DESYNCS=$((DESYNCS + 1))
		log "pc answers keys: harness desync ${DESYNCS}; screen in ${dir}"
		((DESYNCS < MAX_DESYNC)) || finish 1
		recover
		return 0
	fi
	local dir pid
	incident freeze
	dir="${INCIDENT_DIR}"
	FREEZES=$((FREEZES + 1))
	pid="$(pc_pid)"
	log "FREEZE: pc (pid ${pid}) does not answer keys for ${PROBE_TIMEOUT}s"
	cat "/proc/${pid}/status" >"${dir}/proc-status.txt" 2>/dev/null || true
	for t in /proc/"${pid}"/task/*; do
		printf '%s %s %s\n' "${t##*/}" "$(cat "${t}/comm" 2>/dev/null)" "$(cat "${t}/wchan" 2>/dev/null)"
	done >"${dir}/threads.txt" 2>/dev/null || true
	kill -QUIT "${pid}" 2>/dev/null || true
	for _ in $(seq 50); do kill -0 "${pid}" 2>/dev/null || break; sleep 0.1; done
	cp "${PC_STDERR}" "${dir}/goroutines.txt"
	log "goroutine dump: ${dir}/goroutines.txt"
	if [[ "${ON_FREEZE}" == restart ]]; then
		recover
		return 0
	fi
	finish 1
}

# recover puts every file back in ROOT_A and restarts pc there when it is gone.
recover() {
	pc_alive || start_pc
	keys Escape
	sleep 0.3
	gather
	keys BSpace # the panel may sit in an emptied directory, where Navigate to does not open
	sleep 0.5
	X="${ROOT_A}"
	Y="${ROOT_B}"
	navigate "${X}" || true
}

# navigate DIR: "/" (Navigate to), clear the field, type DIR, Enter; waits for the left title.
navigate() {
	keys /
	wait_for "Navigate to dialog" "${UI_TIMEOUT}" on_screen "Navigate to" || return 1
	keys C-u
	text "$1"
	keys Enter
	wait_for "left panel at $1" "${UI_TIMEOUT}" left_at "$1"
}

# select_all: Select group with pattern "*.*" (the data files; not keep/ or a directory).
select_all() {
	keys +
	wait_for "Select group dialog" "${UI_TIMEOUT}" on_screen "Select group" || return 1
	text "*.*"
	keys Enter
	wait_for "Select group closed" "${UI_TIMEOUT}" off_screen "Select group"
}

# churn rewrites CHURN random files of DIR with new random content of a similar size.
churn() {
	((CHURN > 0)) || return 0
	local f
	find "$1" -maxdepth 1 -type f | shuf -n "${CHURN}" | while read -r f; do
		if (($(stat -c %s "${f}") > 1000000)); then fill "${f}" "$(large_size)"; else fill "${f}" "$(small_size)"; fi
	done
}

# op_mkdir_move: in X, F7 "and move selected" into X/SUB.
op_mkdir_move() {
	OPNUM=$((OPNUM + 1))
	local t0 ui disk
	select_all || return 1
	keys F7
	wait_for "Create directory dialog" "${UI_TIMEOUT}" on_screen "Create directory" || return 1
	ui="${WAITED_MS}"
	# pc reads keys in order: name, Tab to the actions, "m" picks "and move selected", Enter OK.
	text "${SUB}"
	keys Tab
	keys m
	t0="$(now_ms)"
	keys Enter
	wait_for "files moved into ${X}/${SUB}" "${OP_TIMEOUT}" files_in "${X}/${SUB}" "${TOTAL}" || return 1
	disk=$(($(now_ms) - t0))
	DONE=$((DONE + 1))
	log "op ${OPNUM} cycle ${CYCLE} mkdir+move ${X##*/}/${SUB} dialog_ms=${ui} disk_ms=${disk}"
}

# op_move: in X/SUB, F6 to Y.
op_move() {
	OPNUM=$((OPNUM + 1))
	local t0 ui disk
	navigate "${X}/${SUB}" || return 1
	select_all || return 1
	keys F6
	wait_for "Move dialog" "${UI_TIMEOUT}" on_screen "Destination:" || return 1
	ui="${WAITED_MS}"
	keys C-u
	text "${Y}/"
	t0="$(now_ms)"
	keys Enter
	wait_for "files moved to ${Y}" "${OP_TIMEOUT}" files_in "${Y}" "${TOTAL}" || return 1
	disk=$(($(now_ms) - t0))
	DONE=$((DONE + 1))
	log "op ${OPNUM} cycle ${CYCLE} move ${X##*/}/${SUB} -> ${Y##*/} dialog_ms=${ui} disk_ms=${disk}"
	# pc offers to delete the emptied X/SUB (only that: X still holds keep/). Yes (the default).
	wait_for "Delete empty leftover dir dialog" "${UI_TIMEOUT}" on_screen "Delete empty leftover dir" || return 1
	keys Enter
	wait_for "${X}/${SUB} deleted" "${OP_TIMEOUT}" gone "${X}/${SUB}" || return 1
	wait_for "left panel back at ${X}" "${UI_TIMEOUT}" left_at "${X}"
}

START_TS="$(date +%s)"
finish() {
	local secs=$(($(date +%s) - START_TS))
	{
		echo "operations: ${OPNUM:-0} of ${OPS} started, ${DONE:-0} completed"
		echo "cycles:     ${CYCLE:-0}"
		echo "freezes:    ${FREEZES}"
		echo "desyncs:    ${DESYNCS}"
		echo "duration:   ${secs}s"
		echo "data:       ${SMALL} small + ${LARGE} large files, churn ${CHURN}/cycle"
		echo "roots:      ${ROOT_A} ${ROOT_B}"
		echo "pc:         ${PC_BIN} ($(cd "${REPO}" && git rev-parse --short HEAD))"
		echo "results:    ${RESULTS}"
	} | tee "${RESULTS}/summary.txt"
	if [[ "${1:-0}" -eq 0 ]] || pc_alive; then
		keys F10 2>/dev/null || true
		sleep 0.5
	fi
	"${TM[@]}" kill-server 2>/dev/null || true
	exit "${1:-0}"
}
trap 'finish 130' INT TERM

# --- run ---------------------------------------------------------------------------------------

OPNUM=0
DONE=0
CYCLE=0
STUCK_AT=""
X="${ROOT_A}"
Y="${ROOT_B}"
start_pc
log "pc running; watch with: tmux -L ${SOCK} attach -t ${SESSION}"
if [[ "${ATTACH}" == 1 ]]; then
	read -r -p "attach now, then press Enter here to start " _
fi

while ((OPNUM < OPS)); do
	CYCLE=$((CYCLE + 1))
	SUB="$(printf 's%04d' "${CYCLE}")"
	churn "${X}"
	if ! navigate "${X}"; then stuck; continue; fi
	if ! op_mkdir_move; then stuck; continue; fi
	((OPNUM < OPS)) || break
	if ! op_move; then stuck; continue; fi
	tmp="${X}"
	X="${Y}"
	Y="${tmp}"
	((PAUSE == 0)) || sleep "${PAUSE}"
done
log "done"
finish 0

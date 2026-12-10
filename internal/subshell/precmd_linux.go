//go:build linux

package subshell

import (
	"path/filepath"
	"strings"
)

// shellLaunch is how a shell is started with the prompt hook loaded: extra argv after the
// executable, extra environment, and rc files to write into a fresh temp dir (name -> content).
type shellLaunch struct {
	args  []string
	env   []string
	files map[string]string
}

// hookNeedsDir reports whether [hookLaunch] wants a temp dir for the shell (bash and zsh
// load the hook from rc files; fish takes it on the command line).
func hookNeedsDir(shell string) bool {
	switch filepath.Base(shell) {
	case "bash", "zsh":
		return true
	}
	return false
}

// hookLaunch returns how to start an interactive shell with the prompt hook loaded, or false
// for shells without a known hook (the /proc fallback applies). dir is the temp dir the files
// are written to (see [hookNeedsDir]); environ is the environment the shell would inherit.
// The hook is never typed into the PTY: it reaches the shell through its launch arguments, so
// no line editor can ever echo or redraw it.
func hookLaunch(shell, dir string, environ []string) (shellLaunch, bool) {
	hook := precmdHook(shell)
	switch filepath.Base(shell) {
	case "bash":
		// --rcfile replaces both /etc/bash.bashrc and ~/.bashrc, so the rc file sources them.
		rc := filepath.Join(dir, "bashrc")
		return shellLaunch{
			args: []string{"--rcfile", rc, "-i"},
			files: map[string]string{"bashrc": "[ -f /etc/bash.bashrc ] && . /etc/bash.bashrc\n" +
				"[ -f ~/.bashrc ] && . ~/.bashrc\n" + hook + "\n"},
		}, true
	case "zsh":
		// zsh reads $ZDOTDIR/.zshenv then $ZDOTDIR/.zshrc: both forward to the user's own
		// files with the original ZDOTDIR (or none) restored, then .zshrc appends the hook.
		orig, set := "", ""
		for _, kv := range environ {
			if v, ok := strings.CutPrefix(kv, "ZDOTDIR="); ok {
				orig, set = v, "1"
			}
		}
		return shellLaunch{
			args: []string{"-i"},
			env:  []string{"ZDOTDIR=" + dir, "PC_ORIG_ZDOTDIR=" + orig, "PC_ORIG_ZDOTDIR_SET=" + set},
			files: map[string]string{
				".zshenv": "_pc_tmp=$ZDOTDIR\n" +
					"if [ -n \"$PC_ORIG_ZDOTDIR_SET\" ]; then ZDOTDIR=$PC_ORIG_ZDOTDIR; else unset ZDOTDIR; fi\n" +
					"if [ -f \"${ZDOTDIR:-$HOME}/.zshenv\" ]; then . \"${ZDOTDIR:-$HOME}/.zshenv\"; fi\n" +
					"_pc_zdotdir=$ZDOTDIR _pc_zdotdir_set=${ZDOTDIR+1}\n" +
					"ZDOTDIR=$_pc_tmp\n",
				".zshrc": "if [ -n \"$_pc_zdotdir_set\" ]; then ZDOTDIR=$_pc_zdotdir; else unset ZDOTDIR; fi\n" +
					"if [ -f \"${ZDOTDIR:-$HOME}/.zshrc\" ]; then . \"${ZDOTDIR:-$HOME}/.zshrc\"; fi\n" +
					"unset PC_ORIG_ZDOTDIR PC_ORIG_ZDOTDIR_SET _pc_tmp _pc_zdotdir _pc_zdotdir_set\n" + hook + "\n",
			},
		}, true
	case "fish":
		// -C runs after config.fish and before the first prompt, so the wrapper sees the
		// user's fish_prompt.
		return shellLaunch{args: []string{"-i", "--init-command", hook}}, true
	}
	return shellLaunch{}, false
}

// precmdHook returns the shell code (loaded at startup by [hookLaunch]) that hooks its prompt:
// every prompt writes $PWD to child fd 3 (the cwd pipe — MC's subshell_pipe mechanism, see
// init_subshell_precmd in mc/src/subshell/common.c; we drop MC's `kill -STOP $$` because
// busy detection uses TIOCGPGRP instead). The reported pwd is logical, so panel sync keeps
// symlinked paths as typed. Empty for shells without a known hook — /proc fallback applies.
// Doubles as the "prompt cycle completed" signal for [Subshell.Chdir]: each line bumps
// Subshell.cwdGen and broadcasts cwdCond, which Chdir waits on to know when it's safe to
// stop muting the injected cd's echo from the terminal panel emulator. It also binds
// [chdirStashLine]/[chdirRestoreLine] to widgets that park and restore the pending command line.
func precmdHook(shell string) string {
	switch filepath.Base(shell) {
	case "bash":
		// ponytail: string form; MC also handles bash>=5.1 array PROMPT_COMMAND if it ever bites.
		return "PROMPT_COMMAND=${PROMPT_COMMAND:+$PROMPT_COMMAND;}'pwd >&3'; " +
			"_pc_stash() { _pc_line=$READLINE_LINE _pc_point=$READLINE_POINT READLINE_LINE= READLINE_POINT=0; }; " +
			"_pc_restore() { READLINE_LINE=$_pc_line READLINE_POINT=$_pc_point _pc_line=; }; " +
			"for _pc_m in emacs vi-insert; do bind -m $_pc_m -x '\"\\e[57344;7u\": _pc_stash'; " +
			"bind -m $_pc_m -x '\"\\e[57345;7u\": _pc_restore'; done"
	case "zsh":
		return "_pc_precmd() { pwd >&3; }; precmd_functions+=(_pc_precmd); " +
			"_pc_stash() { _pc_line=$BUFFER _pc_cursor=$CURSOR; BUFFER=; }; " +
			"_pc_restore() { BUFFER=$_pc_line; CURSOR=$_pc_cursor; _pc_line=; }; " +
			"zle -N _pc_stash; zle -N _pc_restore; for _pc_m in emacs viins; do " +
			"bindkey -M $_pc_m '\\e[57344;7u' _pc_stash; bindkey -M $_pc_m '\\e[57345;7u' _pc_restore; done"
	case "fish":
		return "functions -q fish_prompt_pc; or functions -c fish_prompt fish_prompt_pc; " +
			"function fish_prompt; echo \"$PWD\" >&3; fish_prompt_pc; end; " +
			// The line is kept as a list of its lines and rebuilt with commandline -i: fish 3.0
			// has no `string collect`, and a joined value would split again in a substitution.
			"function _pc_stash; set -g _pc_line (commandline); set -g _pc_cursor (commandline -C); commandline ''; end; " +
			"function _pc_restore; commandline -- \"$_pc_line[1]\"; set -q _pc_line[1]; and set -e _pc_line[1]; " +
			"for _pc_l in $_pc_line; commandline -i -- \\n$_pc_l; end; commandline -C $_pc_cursor; set -e _pc_line; end; " +
			"for _pc_m in default insert; bind -M $_pc_m \\e\\[57344\\;7u _pc_stash; bind -M $_pc_m \\e\\[57345\\;7u _pc_restore; end"
	default:
		return ""
	}
}

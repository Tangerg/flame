package main

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/Tangerg/flame/sdk/go/environment"
)

// Restore the user's startup paths before loading their interactive profile.
// The OSC records are display hints only. They never authorize a file read,
// an agent share or a command.
const zshProfile = `
unset ZDOTDIR
if [[ -r $HOME/.zshrc ]]; then source "$HOME/.zshrc"; fi
_flame_before() {
  # Without a history nothing was typed, and several lines make no name.
  local line=$1
  if [[ -z $line || $line == *[[:cntrl:]]* ]]; then line=$2; fi
  if [[ $line != *[[:cntrl:]]* ]]; then printf '\033]633;E;%s\007' "$line"; fi
  printf '\033]133;C\007'
}
_flame_prompt() {
  local rc=$?
  printf '\033]133;D;%d\007' "$rc"
  if [[ $PWD != *[[:cntrl:]]* ]]; then printf '\033]633;P;Cwd=%s\007' "$PWD"; fi
  printf '\033]133;A\007'
}
if [[ -o interactive ]]; then
  preexec_functions+=(_flame_before)
  precmd_functions=(_flame_prompt "${precmd_functions[@]}")
fi
`

const bashProfile = `
if [[ -r $HOME/.bashrc ]]; then source "$HOME/.bashrc"; fi
_flame_prompt() {
  local rc=$?
  printf '\033]133;D;%d\007' "$rc"
  if [[ $PWD != *[[:cntrl:]]* ]]; then printf '\033]633;P;Cwd=%s\007' "$PWD"; fi
  printf '\033]133;A\007'
  return "$rc"
}
if [[ $(declare -p PROMPT_COMMAND 2>/dev/null) == 'declare -a '* ]]; then
  PROMPT_COMMAND=(_flame_prompt "${PROMPT_COMMAND[@]}")
else
  PROMPT_COMMAND="_flame_prompt"$'\n'"$PROMPT_COMMAND"
fi
PS0=$'\033]133;C\007'"$PS0"
`

func shellEnvironment() []string {
	entries := environment.With(environment.Account(os.Environ()), "TERM=xterm-256color", "COLORTERM=truecolor")
	if cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_CTYPE"), os.Getenv("LANG")) != "" {
		return entries
	}
	// A service starts without a locale, but the screen reads UTF-8.
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "UTF-8"
	}
	return append(entries, "LC_CTYPE="+locale)
}

// accountShell is the shell that the person chose for their account.
func accountShell() string {
	if shell := os.Getenv("SHELL"); filepath.IsAbs(shell) {
		return shell
	}
	// Desktop services need not inherit SHELL from a login session.
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	if _, err := os.Stat("/bin/bash"); err == nil {
		return "/bin/bash"
	}
	return "/bin/sh"
}

// shellCommand also returns the folder with the startup files of the shell, if
// it has any. It can go once the shell has ended.
func shellCommand(directory string) (*exec.Cmd, string, error) {
	shell := accountShell()
	cmd := exec.Command(shell, "-i")
	cmd.Dir = directory
	cmd.Env = shellEnvironment()
	kind := filepath.Base(shell)
	if kind != "zsh" && kind != "bash" {
		return cmd, "", nil
	}
	dir, err := os.MkdirTemp("", "flame-shell-")
	if err != nil {
		return nil, "", err
	}
	rc := filepath.Join(dir, ".bashrc")
	if kind == "bash" {
		err = os.WriteFile(rc, []byte(bashProfile), 0o600)
		cmd.Args = []string{shell, "--rcfile", rc, "-i"}
	} else {
		cmd.Env = append(cmd.Env, "ZDOTDIR="+dir)
		err = os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(`if [[ -r $HOME/.zshenv ]]; then source "$HOME/.zshenv"; fi`), 0o600)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, ".zshrc"), []byte(zshProfile), 0o600)
		}
	}
	if err != nil {
		return nil, "", errors.Join(err, os.RemoveAll(dir))
	}
	return cmd, dir, nil
}

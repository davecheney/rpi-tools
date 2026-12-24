#!/usr/bin/env bash
# Flash an ELF file in a tmux pane, then open the serial console in it.
# In the console, Ctrl-T Ctrl-B turns the break (reset) on, the same again
# turns it off. Ctrl-] exits.
# Usage: pane-flash.sh PANE PORT [--save NAME] program.elf
set -euo pipefail
pane=$1 port=$2
shift 2
flash=$(cd "$(dirname "$0")" && pwd)/uboot-flash.py
tmux respawn-pane -k -t "$pane" \
	"$(printf '%q ' "$flash" "$@" "$port"); exec python3 -m serial.tools.miniterm --raw --eol CR $(printf '%q' "$port") 115200"

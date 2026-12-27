#!/bin/sh
# Runs in the program's folder, as the account that is shown before installing.
# Build your program here: download, compile, "npm ci", "python3 -m venv" and so on.
set -eu
python3 -m py_compile service.py
echo "${OLD_VERSION:-nothing}" > "$DATA_DIR/installed-over"
echo "Ready in $PROGRAM_DIR"

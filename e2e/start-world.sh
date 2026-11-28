#!/bin/sh
set -eu
world_dir=$(mktemp -d "${TMPDIR:-/tmp}/blue-star-e2e.XXXXXXXX")
world_pid=
cleanup() {
  if [ -n "$world_pid" ]; then
    kill "$world_pid" 2>/dev/null || true
    wait "$world_pid" 2>/dev/null || true
  fi
  rm -rf "$world_dir"
}
trap cleanup EXIT
trap 'exit 0' INT TERM
cd server
go build -o "$world_dir/blue-star" .
ADDR=127.0.0.1:18182 DB_PATH="$world_dir/world.db" "$world_dir/blue-star" &
world_pid=$!
wait "$world_pid"

#!/bin/sh
# Run a network root and the helpdesk service on this machine.
#   scripts/local.sh start   build and start both, keeping earlier state
#   scripts/local.sh stop    stop them
#   scripts/local.sh reset   stop them and delete their state and test identities
set -eu
cd "$(dirname "$0")/.."
run=.local

stop() {
  for name in network service; do
    if [ -f "$run/$name.pid" ]; then
      pid=$(cat "$run/$name.pid")
      # Only stop a process that is still the one this script started.
      case "$(ps -p "$pid" -o command= 2>/dev/null)" in
        *"$run/bin/channel-"*) kill "$pid" ;;
      esac
      rm "$run/$name.pid"
    fi
  done
}

case "${1:-}" in
start)
  stop
  mkdir -p "$run/bin"
  go build -o "$run/bin/" ./cmd/...
  "$run/bin/channel-network" -local 127.0.0.1:8700 -state "$run/state/network" >"$run/network.log" 2>&1 &
  echo $! >"$run/network.pid"
  "$run/bin/channel-service" -local 127.0.0.1:8701 -config examples/helpdesk.json -network http://127.0.0.1:8700 \
    -state "$run/state/service" >"$run/service.log" 2>&1 &
  echo $! >"$run/service.pid"
  tries=0
  until curl -fs -o "$run/ready" http://127.0.0.1:8700/ && curl -fs -o "$run/ready" http://127.0.0.1:8701/; do
    tries=$((tries + 1))
    [ "$tries" -lt 50 ] || { echo "Not ready after 10 seconds. See reference/$run/*.log" >&2; exit 1; }
    sleep 0.2
  done
  echo "Network http://127.0.0.1:8700, helpdesk http://127.0.0.1:8701, logs in reference/$run"
  ;;
stop) stop ;;
reset)
  stop
  rm -rf "$run/state" "$run/homes"
  ;;
*)
  sed -n '2,5s/^# //p' "$0"
  exit 1
  ;;
esac

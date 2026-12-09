#!/usr/bin/env bash
# Replays the scenario from the brief against a running service.
# Station (configs/station.json): 400 kW grid, 2 chargers x 300 kW, connectors c1 c2 | c3 c4.
# After each step it prints the allocation of every connector and checks it against
# the expected one. Exits with 1 if any step does not match.
# Usage: ./scripts/demo.sh [base-url]      (default http://localhost:8000)
set -euo pipefail
B="${1:-http://localhost:8000}"
failed=0

j() { curl -sS -H 'Content-Type: application/json' "$@"; echo; }
say() { printf '\n\033[34m### %s\033[0m\n' "$1"; }

# allocations prints "c1=300 c2=0 c3=0 c4=0" from GET /station (curl, grep, sed only).
allocations() {
  curl -sS "$B/station" | grep -o '"connector_id":"[^"]*"\|"allocated_power_kw":[0-9]*' |
    sed -e 's/"connector_id":"\(.*\)"/\1/' -e 's/"allocated_power_kw"://' | paste -d '=' - - | paste -sd ' ' -
}

# expect "c1=300 c2=0 c3=0 c4=0": compares the station's allocations with the expected ones.
expect() {
  local got; got="$(allocations)"
  if [ "$got" = "$1" ]; then
    printf '\033[32m✓ allocated kW: %s\033[0m\n' "$got"
  else
    printf '\033[31m✗ allocated kW: %s (expected %s)\033[0m\n' "$got" "$1"
    failed=1
  fi
}

say "Vehicle 1 plugs into c1 asking 300 kW -> alone, it gets 300"
j -X PUT "$B/station/connectors/c1/session" -d '{"session_id": "v1", "requested_power_kw": 300}'
expect "c1=300 c2=0 c3=0 c4=0"

say "Vehicle 2 plugs into c3 asking 300 kW -> the 400 kW grid is shared: 200 / 200"
j -X PUT "$B/station/connectors/c3/session" -d '{"session_id": "v2", "requested_power_kw": 300}'
expect "c1=200 c2=0 c3=200 c4=0"

say "Vehicle 3 plugs into c4 asking 300 kW -> 400 / 3 in whole kW: 134 / 133 / 133 (leftover kW in station order)"
j -X PUT "$B/station/connectors/c4/session" -d '{"session_id": "v3", "requested_power_kw": 300}'
expect "c1=134 c2=0 c3=133 c4=133"

say "Vehicle 2 (c3) tapers to 40 kW -> its unused share goes to c1 and c4 at once: 180 / 40 / 180"
j -X PATCH "$B/station/connectors/c3/session" -d '{"requested_power_kw": 40}'
expect "c1=180 c2=0 c3=40 c4=180"

say "c1 faults -> its session is dropped, c4 takes the freed power up to charger-2's limit: 0 / 40 / 260"
j -X PATCH "$B/station/connectors/c1" -d '{"available": false}'
expect "c1=0 c2=0 c3=40 c4=260"

say "Vehicles 2 and 3 leave (c3, c4), c1 recovers -> the station is idle"
curl -sS -X DELETE "$B/station/connectors/c3/session" -o /dev/null -w '%{http_code}\n'
curl -sS -X DELETE "$B/station/connectors/c4/session" -o /dev/null -w '%{http_code}\n'
j -X PATCH "$B/station/connectors/c1" -d '{"available": true}'
expect "c1=0 c2=0 c3=0 c4=0"

say "OPS view"
j "$B/station"

if [ "$failed" -ne 0 ]; then
  printf '\n\033[31mSome allocations did not match.\033[0m\n'
  exit 1
fi
printf '\n\033[32mEvery allocation matched.\033[0m\n'

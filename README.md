# Electra technical assessment: station Load Management

The "brain" of a charging station. Given who is plugged in and what each vehicle
asks for, it decides how much power every connector may deliver right now. It
decides again on every event (connect, demand change, disconnect, fault).

Go + gin (same stack as the API template), in-memory state, REST/JSON, one Docker image.

## Run and test it

**Prerequisites:** Docker with Compose v2. That's all. `make` is optional (every target is a
one-line `docker` command, shown below), and Go 1.27 is only needed to run it without Docker.

### 1. Start the service

```bash
make up                      # = docker compose --profile api up -d --build
curl localhost:8000/health   # {"status":"ok"}
```

The API listens on port `8000` with the station in
`load-management/configs/station.json` (400 kW grid, 2 chargers of 300 kW, 2 connectors each).
Open **http://localhost:8000/swagger/index.html** to browse and call every endpoint from the browser.
`make logs` shows each event and the new allocation, with how long it took.

### 2. Replay the brief's scenario

```bash
make demo                    # = ./scripts/demo.sh http://localhost:8000
```

It prints each step, the JSON answer, then every connector's allocation checked against the
expected one (`✓` / `✗`; the script exits with `1` on a mismatch). Expected allocations (kW):

| Step | c1 | c2 | c3 | c4 |
|---|---|---|---|---|
| vehicle 1 plugs into c1 (asks 300) | 300 | 0 | 0 | 0 |
| vehicle 2 plugs into c3 (asks 300): grid shared | 200 | 0 | 200 | 0 |
| vehicle 3 plugs into c4 (asks 300): 400 / 3, leftover kW in station order | 134 | 0 | 133 | 133 |
| vehicle 2 (c3) tapers to 40 | 180 | 0 | 40 | 180 |
| c1 faults: its session is dropped, c4 takes the freed power up to charger-2's limit | 0 | 0 | 40 | 260 |
| vehicles 2 and 3 leave (c3, c4), c1 recovers | 0 | 0 | 0 | 0 |

### 3. Try your own scenario

```bash
B=localhost:8000
curl -X POST $B/connectors/c1/session -d '{"session_id": "s1", "requested_power_kw": 300}'   # connect
curl -X POST $B/connectors/c2/session -d '{"session_id": "s2", "requested_power_kw": 300}'   # same charger: 150 / 150
curl -X PUT  $B/connectors/c2/session/demand -d '{"requested_power_kw": 50}'                 # taper: 250 / 50
curl -X PUT  $B/connectors/c1/availability -d '{"available": false}'                         # fault
curl -X DELETE $B/connectors/c2/session                                                      # disconnect
curl $B/station                                                                              # OPS view
```

To test **another station layout**, edit `load-management/configs/station.json` (or point
`STATION_CONFIG_FILE` at another file) and run `make up` again. The state is in memory, so a
restart starts from an empty station.

### 4. Run the automated tests

```bash
make test-docker   # only Docker needed: runs the tests in the official golang image
make test          # same, with a local Go 1.27
make test-unit     # same, in the dev container (make up-dev)
```

All three run `go test -race -count=1 ./...`: unit tests and the end-to-end HTTP scenarios.
Without `make`: `docker run --rm -v "$PWD/load-management":/src -w /src golang:1.27.4 go test -race ./...`.

### 5. Stop

```bash
make down
```

**Without Docker:** `cd load-management && go run ./cmd/api`.

| Env var | Default | Meaning |
|---|---|---|
| `API_PORT` | `8000` | listen port |
| `STATION_CONFIG_FILE` | `configs/station.json` | station loaded at startup |

The station is described in JSON, so the program adapts to any site:

```json
{ "id": "electra-demo", "grid_capacity_kw": 400,
  "chargers": [
    { "id": "charger-1", "max_power_kw": 300, "connectors": [{ "id": "c1", "max_power_kw": 300 }, { "id": "c2", "max_power_kw": 300 }] },
    { "id": "charger-2", "max_power_kw": 300, "connectors": [{ "id": "c3", "max_power_kw": 300 }, { "id": "c4", "max_power_kw": 300 }] } ] }
```

## API

| Method and path | Caller | Purpose |
|---|---|---|
| `POST /connectors/{id}/session` `{"session_id", "requested_power_kw"}` | charger | vehicle connects (`201`) |
| `PUT /connectors/{id}/session/demand` `{"requested_power_kw"}` | charger | demand changes: charging curve, taper |
| `DELETE /connectors/{id}/session` | charger | vehicle disconnects (`204`, idempotent) |
| `PUT /connectors/{id}/availability` `{"available"}` | charger / OPS | fault or recovery |
| `GET /connectors/{id}` | charger | the connector's current allocation |
| `GET /station` | OPS | every connector (status, requested, allocated), total load, available power |
| `GET /health` | infra | the service is up (Docker healthcheck) |
| `GET /swagger/index.html` | anyone | interactive API documentation (Swagger UI) |

The full contract (payloads, examples, every status code) is generated from the handlers'
[swaggo](https://github.com/swaggo/swag) annotations: browse it at `/swagger/index.html`, or read
`load-management/docs/swagger.yaml`. After changing a handler or a DTO, run `make swagger`.

Every event answers with the new state of its connector, so the charger needs no
second call. Errors: `400` invalid body (unknown fields are rejected, so a typo
never becomes 0 kW), `404` unknown connector or no session, `409` connector
occupied or unavailable.

## Architecture decisions and trade-offs

| Decision | Why | Trade-off / what we gave up | Way out if it matters |
|---|---|---|---|
| **REST/JSON over HTTP**, one Docker image | Chargers send small, infrequent events. REST is easy to run, test and demo with `curl` and Swagger. | Chargers must poll `GET /connectors/{id}` to learn that their allocation dropped because of another vehicle. No typed contract, no streaming (gRPC). | In production chargers speak **OCPP**: the brain pushes limits with `SetChargingProfile`. That is one more driving adapter; the application layer does not change. |
| **Recompute the whole station, synchronously, on every event** | One code path for every event. The answer to the charger already holds its new allocation. A few dozen connectors take microseconds (logged), far below the 1 s budget. | Cost grows with the number of sessions per event. No batching of bursts. | Incremental updates or a debounced event loop, only if a station gets thousands of connectors. |
| **Max-min fairness** (details below) | Never wastes power, never starves anyone, and the result is unique and does not depend on arrival order. | Ignores arrival order, SoC and customer tier. | Weighted max-min or priority classes: only the `Allocator` changes. |
| **Hexagonal / clean layers** (template's layout) | The allocator and the use cases are tested without HTTP or storage. Adapters (OCPP, Postgres) can be added without touching the domain. | More files and indirection than a single `main.go` for a small service. | Accepted: the layers are thin, and swapping storage or protocol is a stated next step. |
| **In-memory repository behind a domain port** | No database to run. Load management state is short-lived: chargers re-announce their sessions. | A restart loses the sessions. One process, so no high availability. | Postgres/Redis implementation of `StationRepository`: changes only `infra/` and `bootstrap/`. |
| **One station per process, every event serialised** (unit of work = mutex) | No race between two events: each one reads, allocates and saves atomically. Easy to reason about. | No parallelism between events of the same station (not needed at this rate). | With a shared database: a transaction or optimistic locking (version column) per station. |
| **Station read from a JSON file at startup** | The program adapts to any site without code changes, and the file is easy to review. | Changing the layout needs a restart. | A `PUT /station/config` endpoint that reuses `Configure`. |
| **The charger reports the effective demand** (`requested_power_kw`) | The charger knows the vehicle limit and its charging curve. The brain only needs one number per session. | The vehicle limit is not visible in the API or the OPS view. | A vehicle model in the session (limit, id) capping the demand. |
| **Whole kW (`int`)** | Exact arithmetic: no rounding errors, no `NaN`/`Inf`. | 7.4 kW must be reported as 7 kW. Uneven splits need the leftover-kW rule. | Integer watts: same exactness, finer unit. |
| **Faults drop the session** | A faulted connector can never hold phantom power. | The charger must reconnect the session after recovery. | Keep the session but give it 0 kW while unavailable. |

## Allocation policy: max-min fairness

All powers are **whole kW** (`int`): the API refuses decimals with a `400`.

Each session's cap is `min(requested, connector limit, charger limit)`. Every session
then rises at the same rate ("progressive filling") until one of these stops it:

1. it reaches its own cap,
2. its charger reaches its limit (all of that charger's sessions stop),
3. the grid is exhausted (everyone stops).

| Situation (400 kW grid, 2 x 300 kW chargers) | Result |
|---|---|
| one vehicle wants 300 | 300 |
| a second one arrives on the other charger | 200 / 200 |
| one of them tapers to 40 | 40 / 300 (the freed power moves at once) |
| two vehicles on the same charger | 150 / 150 (charger limit), even if the grid has more |

**Leftover kW.** Shares don't always divide evenly (400 kW for 3 sessions = 133.33). The leftover kW
are handed out one at a time, in station order (charger order, then connector order, as configured)
to sessions that can still take more: 400 / 3 gives **134 / 133 / 133**. No power is wasted, shares
never differ by more than 1 kW, and the result is deterministic. Station order, not arrival order,
breaks the tie, so the policy stays independent of who arrived first.

Why this over the alternatives:
- **Equal split** wastes the share of a vehicle that needs less.
- **Proportional** keeps everyone below their request even when there is spare power.
- **First come, first served** starves late arrivals.

Max-min fixes all three, and its result is **unique and order independent**.

Trade-off: the policy ignores arrival order, SoC and customer tier. Weighted
max-min or priority classes would change only the `Allocator`.

## Edge cases

| Case | Behaviour |
|---|---|
| Two vehicles plug in at the same instant | Events are serialised (unit of work = mutex). The result does not depend on order, so both get the same share. |
| Vehicle asks more than the station can give | It gets a reduced offer, never a refusal. The offer rises as soon as power frees up. |
| Request drops (taper) | It is reallocated synchronously in the same request. |
| Charger/connector disappears (fault) | `PUT .../availability {false}` drops its session and releases its power. New sessions on it get `409`. |
| Duplicate connect | Same `session_id`: treated as a retry, the demand is updated. Different `session_id`: `409`. |
| Duplicate disconnect | `204` (idempotent). |
| Zero or one charger, zero grid | No special case, covered by tests. |

## Assumptions and simplifications

- **`requested_power_kw` is the effective demand.** The charger reports it after
  applying the vehicle limit and charging curve, and sends a new value whenever it changes.
- **Power stacks are not modelled.** A 225 kW charger made of 3 x 75 kW blocks is
  treated as divisible (112.5 / 112.5, where the hardware can only do 150 / 75).
  To model it: add `stack_kw` per charger, then a rounding pass after allocation
  (floor to whole stacks, give leftover stacks to the sessions that can use them).
- **No BESS** (optional part). It would add `min(discharge, ...)` to the supply while
  SoC > 10 %, and would charge from spare grid capacity.
- **Phantom sessions** are cleared by an explicit fault event only. A heartbeat plus
  a TTL reaper is the next step for a charger that vanishes silently.
- One process manages **one station**. State is **in memory**, so a restart loses
  sessions. Chargers re-announce them (connect is idempotent).
- **Integer kW.** Integer arithmetic is exact, so there are no rounding errors and no `NaN`/`Inf` to guard
  against. The cost: a 7.4 kW AC wallbox has to be reported as 7 kW, and fair shares need the
  leftover-kW rule above. Moving to integer **watts** would keep the exactness and the precision,
  and change only the unit.

## Architecture

The layers follow the template's hexagonal / clean design. Dependencies point inward only.

```
load-management/
  cmd/api/                  entrypoint
  configs/station.json      station description
  internal/
    domain/
      models/               Station aggregate (chargers, connectors, sessions), validation, errors
      repository/           port: StationRepository
      services/             Allocator (max-min), pure logic, table-tested
    application/
      transaction/          UnitOfWork port
      station/              use cases + request/response DTOs
      mocks/                mockery-generated mocks of the ports (make mock-gen)
    infra/
      memory/               StationRepository + UnitOfWork (mutex) in memory
      config/               env
    api/http/               gin router + handlers (driving adapter)
    bootstrap/              wiring: infra -> applications, station file loading
  docs/                     generated OpenAPI spec (make swagger), served at /swagger
  tests/e2e/                full HTTP scenarios
```

Every event runs in one unit of work: read the station, apply the change, run the
allocator over the whole station, save. This takes microseconds for a few dozen
connectors (the e2e scenario checks < 1 s), so there is no queue and no background
worker to reason about. Swapping the in-memory repository for Postgres/Redis
changes only `infra/` and `bootstrap/`.

## Tests

| Layer | How |
|---|---|
| `domain/services` | allocator, table tests on plain structs (the scenarios of the brief, limits, faults, empty station) |
| `application/*` | unit tests with **mockery** mocks of `StationRepository`, `Allocator`, `UnitOfWork` (testify), config in `load-management/.mockery.yaml` |
| `infra/memory` | copy isolation of the repository, unit of work serialisation under `-race` |
| `tests/e2e` | the whole service over HTTP, real wiring |

How to run them: see [Run the automated tests](#4-run-the-automated-tests).
After changing an interface, `make mock-gen` regenerates the mocks.

## Next steps

1. Heartbeat + TTL reaper against phantom sessions.
2. BESS: boost supply, charge from spare grid, 10 % SoC floor.
3. Stack-aware allocation.
4. Push model (OCPP `SetChargingProfile`), runtime reconfiguration endpoint.
5. Metrics (allocation latency, grid utilisation) and structured logs.

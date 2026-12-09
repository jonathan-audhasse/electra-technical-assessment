# Electra Load Management
Technical assessment for Electra. It is the load management of an EV charging station: the "brain" that decides how much power every connector may deliver.

## Technical test description

A charging station has a limited grid connection (e.g. 400 kW) shared by several chargers (e.g. 2 x 300 kW), each with several connectors. The goal is to implement a service that:
- Distributes the available power across the charging sessions without exceeding the grid capacity, nor the limits of the chargers, connectors and vehicles:
  - a single vehicle on the station can take all the power,
  - when a second vehicle arrives, the power is shared,
  - when the first vehicle leaves, the second one can take all the power it wants.
- Reacts in real time (< 1 s) when a session starts, stops or changes its power demand.
- Exposes APIs for the chargers to report their events, and for Electra OPS to query the station state (connector availability, power availability, ...).
- Adapts to the station configuration (grid, chargers, connectors).

Bonus: a battery (BESS) that can store and deliver power.

## High-Level architecture

- I use a REST API implementation with [gin](https://github.com/gin-gonic/gin).
- I use a simplified Domain Driven Design architecture.
- For the sake of the test, I use an in-memory implementation of the repository layer.
- I use a Unit of Work to manage the transactions on the shared resource: the station's power is shared by every session, so each event reads the station, applies the change, reallocates every session and saves it as one transaction. In memory, the Unit of Work is a mutex: two simultaneous events are applied one after the other and never overwrite each other.

The code is in `load-management/internal`:
- `domain` --> the `Station` aggregate (chargers, connectors, sessions) with its business rules, the allocation algorithm, and the repository interface
- `application` --> the use cases (connect, demand change, disconnect, fault, station state)
- `infra` --> the in-memory repository and the configuration
- `api/http` --> the gin router and handlers
- `bootstrap` --> wires everything together

## Requirements

The following tools need to be installed in order to set up your local environment:
- [docker](https://docs.docker.com/get-started/get-docker)
- [make](https://www.gnu.org/software/make/)

## Run the server 🚀

Local usage:
```sh
# to mount your service
make up
```

The server should be available through the following baseUrl: `http://localhost:8000`. The available endpoints are:
- `GET    /health` --> check that the server is up
- `GET    /station` --> station state for OPS: every connector, total load and available power
- `GET    /station/connectors` --> state of every connector
- `GET    /station/connectors/{id}` --> state of one connector (its allocated power)
- `PATCH  /station/connectors/{id}` --> connector fault or recovery (`{"available": false}`)
- `PUT    /station/connectors/{id}/session` --> a vehicle connects (`{"session_id": "s1", "requested_power_kw": 300}`)
- `PATCH  /station/connectors/{id}/session` --> the vehicle demand changes (`{"requested_power_kw": 40}`)
- `DELETE /station/connectors/{id}/session` --> the vehicle disconnects
- `GET    /swagger/index.html` --> for api docs

The OpenAPI (Swagger) docs are generated in `load-management/docs/` (`swagger.json`, `swagger.yaml`, `docs.go`) by [swag](https://github.com/swaggo/swag), from the godoc annotations of the handlers. To regenerate them after changing a handler:
```sh
make api-docs-gen
```

Every charger event answers with the new state of its connector, including its allocated power.

The station is loaded at startup from `load-management/configs/station.json` (400 kW grid, 2 chargers of 300 kW, 2 connectors each). Edit it and run `make up` again to try another station.

To replay the scenario of the test description and check every allocation:
```sh
make demo
```

## Shutdown the server

```sh
# to shut down your service
make down
```

## Tests

To run all tests (unit and e2e tests) run the following command:
```sh
make test
```

## Help

For more help run:
```sh
make help
```

## Assumptions

I assume the following rules:
- One process manages one station.
- `requested_power_kw` is the effective demand: the charger applies the vehicle limit and its charging curve, and sends a new value each time it changes.
- Powers are whole kW. A decimal value is rejected (`400`).
- A faulted connector loses its session, so it never holds phantom power.
- Sending the same connect event twice (same `session_id`) is a retry: it only refreshes the demand.
- Power stacks are not modelled: a charger's power is considered divisible.

## Edge cases

- __Two vehicles plug in at the same moment__ --> no priority needed: events are applied one at a time (Unit of Work), and max-min fairness does not depend on arrival order, so both get the same share.
- __A vehicle asks more than the station can give__ --> it gets a reduced offer, never a refusal or a queue. Its offer rises as soon as power frees up.
- __A request drops (tapering)__ --> the whole station is reallocated in the same request, so the freed power goes to the others immediately (e.g. 40 / 300).
- __Indivisible power stacks__ (225 kW = 3 x 75 kW) --> simplified away: a charger's power is considered divisible. Modelling it means rounding each allocation down to whole stacks, then giving the leftover stacks to the sessions that can use them.
- __BESS reaches its 10 % floor__ --> BESS is not implemented. It would be one more supply in the allocator: when its charge reaches 10 %, its power is removed from the supply, and the next reallocation lowers the sessions to the grid capacity.
- __A charger or connector disappears__ --> a fault (`PATCH /station/connectors/{id}` with `{"available": false}`) drops its session and frees its power. Without any signal, a heartbeat with a timeout is needed (see next steps).
- __Zero or one charger__ --> no special case in the allocation, covered by tests (empty station, one charger, zero grid).

## Choices and Trade-off

1. __Allocation policy__

I chose max-min fairness ("progressive filling"): every session rises at the same rate until it reaches its request, its connector or charger limit, or the grid limit. The power a session cannot use goes to the others.
- 1 vehicle asking 300 kW --> 300
- 2 vehicles on different chargers --> 200 / 200
- one of them tapers to 40 kW --> 40 / 300

It never wastes power and never starves a vehicle, unlike an equal split, a proportional split or first come first served. When the kW cannot be divided evenly (400 kW for 3 sessions), the leftover kW go one at a time in station order: 134 / 133 / 133.

It ignores the arrival order, the battery level and the customer tier. A weighted policy would only change the `Allocator`.

2. __Reallocation on every event__

Every event recomputes the allocation of the whole station, synchronously, in the same request. It takes a few microseconds (logged), far below the 1 s requirement, and needs no queue nor background worker.

The downside: a charger learns that its allocation dropped (because another vehicle arrived) only by polling `GET /station/connectors/{id}`. In production, chargers speak OCPP and the station would push the new limits (`SetChargingProfile`).

3. __REST API design__

The routes follow the station: the station is a single resource, its connectors are under it, and a connector holds at most one session. So the session is put (`PUT`, idempotent like a charger retry), patched (`PATCH`) and deleted (`DELETE`).

4. __In-memory repository__

The state is kept in memory behind a repository interface defined in the domain. A restart loses the sessions, but the chargers announce them again. Moving to PostgreSQL or Redis only changes the `infra` layer.

The in-memory Unit of Work is a mutex, so it only protects a single process, and events of the station are applied one at a time (fine at this rate). With PostgreSQL it would become a database transaction, with a lock on the station row so that several replicas could serve the same station.

5. __Architecture__

I kept the simplified Domain Driven Design architecture of my API template (see [High-Level architecture](#high-level-architecture)). The business rules (one session per connector, retries, faults) live in the `Station` aggregate, and the application only orchestrates. It might be overkill for this exercise, but each layer is tested on its own.

6. __Power as whole kW (`int`)__

All powers are integers in kW (`int`), not floats. Integer arithmetic is exact: no rounding error when the power is split and summed, so the total never exceeds the grid by a fraction, and two equal shares always compare equal. A decimal value in a request is rejected (`400`).

The downside is the precision: a 7.4 kW AC charger has to be reported as 7 kW, and an uneven split needs the leftover rule (400 kW for 3 sessions: 134 / 133 / 133). Using integer watts would keep the exact arithmetic with a finer precision, by only changing the unit.

## Next steps && Improvement

1. __Robustness__

- Decrease before increase: when reallocating, first send the lower limits, wait for the chargers to confirm, then send the higher ones. Otherwise, for a moment, the old high limit and the new high limit add up above the grid. Keep a safety margin too (e.g. allocate 95 % of the grid).
- Out-of-order and duplicate events: with a timestamp or sequence number per connector, a late "demand 300 kW" cannot overwrite a newer "demand 40 kW". Connect and disconnect are already idempotent.
- Restart and state recovery: in memory, a restart forgets every session while the vehicles keep charging. Durable state is needed (a repository like PostgreSQL).
- Event history: the events are not stored, only the current state of the station. An append-only event log (connect, demand, disconnect, fault, with their resulting allocation) would allow auditing a decision ("why did this vehicle get 40 kW at 14:02?"), replaying the events to rebuild the state after a crash, and testing a new allocation policy on real traffic.
- Phantom sessions: a session is only removed by a disconnect or a fault event. A heartbeat with a timeout would clear the sessions of a charger that disappears silently.

2. __Scalability: one station is the natural unit__

- Partition by station: stations are independent, so each one is a unit of work with a single writer. Scale out by spreading stations across instances, each instance owning a set of stations (lease or consistent hashing). The allocation itself is not the bottleneck: it takes microseconds for tens of connectors.
- One lock per station, not per process: in my example the mutex covers the whole process. With several stations per process, use one lock per station, or one goroutine per station fed by a channel (actor model).
- Persistence: PostgreSQL with a lock on the station row (`SELECT ... FOR UPDATE`).

1. __Operability__

- Structured logs: Go's standard `log/slog`, with a request or event ID to correlate the logs.
- Metrics (Prometheus):
  - allocation latency
  - grid utilisation
  - active sessions
  - rejected events
  - an alert on the invariant: the total allocated power must never exceed the grid capacity
- Health: split liveness and readiness. Readiness means "station loaded and storage reachable".
- Tracing: OpenTelemetry, once there are several services (gateway, broker, load management).

4. __Security__

- Authentication: OCPP security profiles for the chargers, OAuth2 / JWT for OPS.

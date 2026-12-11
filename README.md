# CILS: Customer Identity and Lifecycle Sync

CILS keeps Salesforce and HubSpot in agreement about who each company is and what lifecycle stage it is at. It follows written rules about which tool wins for each field, it is safe when the same change arrives twice, and it keeps a history that explains every decision it made.

- **The design (Part A):** [DESIGN.md](DESIGN.md), about 3 to 4 pages including its tables, starting with a short list of the words it uses.
- **Optional detail:** [docs/reference.md](docs/reference.md). It lists every edge case with the test that proves it, what happens when something is down, the flows, and the vendor facts with sources.
- **Glossary:** [docs/glossary.md](docs/glossary.md), the plain meaning of every word, status and name used in the docs, the API and the code.
- **Demo:** [postman/cils.postman_collection.json](postman/cils.postman_collection.json), or `make demo` in a terminal.

## Run it (Go 1.24, no Docker needed)

| Command | What it does |
| --- | --- |
| `go test ./...` | Runs every test except the Postgres ones, using an in-memory database and pretend versions of Salesforce and HubSpot |
| `make test-race` | The full check before a commit: no cached results, checks for two workers touching the same data, shows test coverage |
| `make run-memory` | Starts the service on port 8080 with invented demo data |
| `make demo` | In a second terminal, runs eight demo steps: a won deal, a repeated message, a "slow down" answer from HubSpot, two possible matches, a manual edit undone, and an explanation |

**With Postgres** (to prove the guarantees that come from a real database). If port 5432 is already used on your machine, add `PG_PORT=55432` to any of these commands:
- `make db-up pgx test-integration`: two copies of the same message at the same moment, several workers at once, a crash in the middle, and a rollback.
- `make sql-check`: every SQL statement run directly through `psql`.
- `make run-postgres`: the service against the local Postgres.

Every time limit, retry setting and lock duration is in `config/development.json`. The service refuses to start if a step inside a piece of work is given more time than the work itself.

## How the code is organised

Every layer depends only on `domain`, the centre, and nothing depends sideways. Only `app` connects the real pieces together. This follows the [Go guide for server projects](https://go.dev/doc/modules/layout): everything under `internal/`, the start-up program under `cmd/`.

![Components](docs/diagrams/components.png)

```
cmd/cils               start-up
internal/
  domain/              the business rules, and the list of every contract between layers
    canonical/         the shared record shapes other teams see (no Salesforce or HubSpot words)
  delivery/            how work comes in: web requests and background workers; time limits start here
  usecase/             the steps of each job: receive, apply, send, match, answer questions
  repository/          storage (Postgres, in-memory) and the translators for Salesforce and HubSpot
  app/                 connects everything together
```

**From the system diagram in DESIGN.md to the code:**

| Part of the diagram | Code layer | Package | Built? |
| --- | --- | --- | --- |
| Salesforce adapter | repository | `repository/salesforce` | Reads deal changes; writing to Salesforce is designed |
| HubSpot adapter | repository | `repository/hubspot` | Built, against the fake HubSpot |
| Rules | domain (the rules) and usecase (the steps of each job) | `domain`, `usecase/inbound`, `usecase/outbound`, `usecase/identity` | Built |
| PBC store | repository | `repository/syncstore` (Postgres), `repository/memstore` | Built |
| Public API | delivery, then usecase | `delivery/http`, then `usecase/query` and `usecase/intake` | Organization by id, history, explain, health, intake |
| Background workers (not drawn) | delivery | `delivery/worker` | Built |
| Event bus | repository | `repository/eventlog` | A stand-in that writes events to the log |
| Deciding review cases, running parked work again | delivery, then usecase | not yet | Designed (the next thing to build) |

Automatic checks stop the build if:
- a layer uses a sibling layer instead of `domain`;
- a Salesforce or HubSpot field or object name appears in the business logic;
- a business rule reads the clock, the network or the database.

Two deliberate differences from the team's usual style:
1. Business rules are methods on the domain types.
2. `domain` has one file per topic.

Every other package keeps the usual `init.go`, `function.go`, `model.go` and `util.go`, with a file only when it has something in it.

## What was built, faked, and left out

- **Built:**
  - A won deal, from start to finish: receive it, drop repeats, apply it in one step, send it to HubSpot with retries, park what cannot be fixed by retrying, open questions for a person, and announce it to other teams.
  - HubSpot's side of the lifecycle field: manual edits undone, our own changes coming back ignored, unknown values set aside.
  - The history and explain addresses.
  - A Postgres store and an in-memory store that follow the same contract.
- **Faked:**
  - Salesforce and HubSpot. The fakes copy their real behaviour: HubSpot's lifecycle only moves forward; "slow down" answers, both per 10 seconds and per day; server errors; bad credentials; and a call that times out after the tool already saved the data.
  - The event bus only writes events to the log.
- **Designed but not built:** new leads moving to Sales, the regular comparison of both tools, merges, privacy deletion, the API for deciding an open question and for running parked work again, and database migrations. All are described in the reference.
- **Out of scope, not built:** user interface, login hardening, deployment setup, real credentials. The Docker Compose file only starts Postgres for tests. The development-only addresses exist only to control the fake HubSpot during the demo.

## Time, assumptions, and what was checked

- **Time:** about 4 hours in total.
  - **30 min, understanding the task:** read the brief, wrote down my own understanding, and compared it with the AI's reading.
  - **30 min, high-level design:** once the open points were clear, drew the high-level design.
  - **1 h, architecture and code setup (my decisions):**
    - a domain-centric clean architecture, with every contract listed in one place (`repository.go`, `usecase.go`);
    - the team's file conventions;
    - Postgres to prove the guarantees, plus an in-memory store for fast tests;
    - time limits set in config and carried by the request context from delivery down to the database;
    - the guardrails: the red flags, the scope, plain language for business readers.
  - **1 h 30 min, the Closed-won slice:** built with the AI inside that structure; I reviewed every rule and test.
  - **30 min, verification and documents:** the tests, the Postgres tests, the Postman demo, and making the documents easy to read.

  I decided the architecture, the code structure and the guardrails. AI drafted much of the code and text inside them. I reviewed every rule and checked that everything works.
- **Riskiest assumptions:**
  1. Email and web domain are good enough to recognise people and companies. Anything unclear goes to a person.
  2. Both Ops teams sign the ownership table, and every other tool writing this data is switched off.
  3. The amount of data fits within the tools' shared API allowances. We measure it in shadow mode first.
- **Checked:**
  - 222 test cases pass, with the check for workers touching the same data switched on.
  - All five Postgres tests pass against PostgreSQL 16 (`make db-up pgx test-integration`): two copies of one message at the same moment, parallel workers, a crash in the middle, a rollback, and a won deal replayed.
  - Every SQL statement ran on PostgreSQL 16 (`make sql-check`).
  - The Postman collection passes against the running service: 33 of 33 checks.

**Tools used:**
- Go standard library, with the pgx v5 driver behind the `postgres` build tag.
- PostgreSQL 16, Docker Compose, Graphviz, Postman and newman.
- Claude (Anthropic) for research, drafting, code, tests and review. How I used it: [ai-usage.md](ai-usage.md).

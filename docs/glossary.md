# CILS glossary

Every word, name and value used in the documents, the API, the stored data and the code, with its plain meaning. Values in `code style` are exactly what the app writes or expects.

## 1. Business words

The full "how the teams use it today / what we propose" table is in [DESIGN.md](../DESIGN.md), section 3.

| Word | Meaning |
| --- | --- |
| Organization | A company we sell to, recognised by its web domain. Sales' "Account" and Marketing's "Company" both mean this. |
| Person | One human, recognised by work email. A Salesforce Lead and a Salesforce Contact are both a Person. (Designed, not built.) |
| Deal | One sales opportunity, with amount, close date and result. Salesforce "Opportunity" and HubSpot "Deal" are both a Deal. |
| Customer | An Organization with at least one won deal. |
| Paying customer | Finance's meaning of customer (someone paying). It becomes its own term when billing joins. |
| Account | Not used, because it meant a company, a target list and a login. |
| Qualified | Not used on its own. Always say marketing qualified or sales qualified. |
| Hand-off | The moment a company or person also gets a record in Salesforce. Before it, Marketing's data wins; after it, Sales' data wins. |
| Owner (of a field) | The one tool whose value wins for that field. |
| Data steward | A person in RevOps who decides the questions CILS will not guess. |
| Schema council | The CILS tech lead plus the Sales Ops and Marketing Ops leads. Both Ops leads must agree before a shared word changes meaning. |

## 2. Lifecycle stages

Stored in the field `lifecycle_stage`, from lowest to highest.

| Value | Meaning | Who may set it |
| --- | --- | --- |
| `subscriber` | Signed up to hear from us | Marketing (HubSpot) |
| `lead` | Showed interest beyond subscribing | Marketing (HubSpot) |
| `marketing_qualified` | Marketing thinks they are ready for Sales | Marketing (HubSpot); the highest stage HubSpot may set |
| `sales_qualified` | Sales has accepted them | Only from Salesforce (designed); HubSpot setting it is a conflict |
| `opportunity` | Has at least one open deal | Only from Salesforce deals (rule LC-ORG-01) |
| `customer` | Has at least one won deal | Only from Salesforce deals (rule LC-ORG-01) |
| `advocate` | A customer who recommends us (HubSpot calls it `evangelist`) | Designed, not used by any rule yet |
| `other` | A stage outside the funnel | Accepted from HubSpot, never derived |
| (empty) | No stage known yet | |

## 3. Deals

| Value | Meaning |
| --- | --- |
| Deal outcome `open`, `won`, `lost` | The result of a deal. The lifecycle rule reads only this, never the stage name. |
| Deal stage `discovery`, `qualification`, `solution`, `proposal`, `negotiation`, `closed_won`, `closed_lost` | Our shared stage names. Several Salesforce stages can map to one of ours. |
| `unclassified` | A Salesforce stage name we do not recognise. Its won or lost result is still read from the stage's flags. |
| Amount | `minor_units` (whole cents, no decimals) plus `currency`. Never converted. |

## 4. Design ideas

| Word | Meaning |
| --- | --- |
| PBC (Packaged Business Capability) | One business job packaged with its own rules, data, owner and contract. Defined by the job, not by technical size. |
| CILS | Customer Identity and Lifecycle Sync: this PBC. |
| Canonical | Our own shared words and record shapes, the same whichever tool the data came from. Code: `internal/domain/canonical`. |
| Adapter (translator) | The code that turns one tool's words into ours and back. The only place Salesforce or HubSpot names appear. |
| Link (identity link) | A saved fact that a Salesforce or HubSpot record is the same as one of our records. Once saved, it sticks. |
| Inbox | The table where every incoming change is saved first, so nothing is lost if CILS crashes. |
| Outbox | The table where every pending write to a tool, and every event, waits until it succeeds. It is saved in the same database step as the decision that created it. |
| Safe to repeat (idempotent) | Doing it twice has the same result as doing it once. |
| Dedupe key | The unique key of an incoming message. A second copy with the same key is ignored. |
| Idempotency key | The unique name of a piece of outgoing work. The same work is never queued twice. |
| Create or update by our id (upsert) | Writing to a tool using our own id, so a retry updates the record instead of making a duplicate. |
| Stale | A change older than one we have already seen. Ignored. |
| Echo | Our own change coming back to us from a tool. Ignored, so there is no loop. |
| Conflict | A tool that is not the owner changed a field. CILS writes the owner's value back and records why. |
| Reassert | Writing the correct value back to a tool after a conflict or an outranked change. |
| Review case | A question CILS will not guess, waiting for a data steward. |
| Parked for a person (dead letter) | Work that failed in a way no retry can fix. It waits, with its error, until someone fixes the cause and runs it again. |
| Retry with backoff and jitter | After a "slow down" or a server error, wait longer each time, plus a random amount, so retries do not all arrive together. |
| Rate limit | The most calls a tool accepts in a period. Above it, the tool answers "slow down". |
| Daily allowance | The most calls a tool accepts per day, shared with every other integration. |
| Lane (priority) | The order outgoing work is claimed in: `0` consent, `1` lifecycle, `2` profile, `3` bulk. Bulk work always waits. |
| Lease | How long a worker may hold a claimed item before another worker may take it over. Makes a crashed worker's work safe to redo. |
| Version (source version) | A tool's own change number for a record. Compared only within that tool. |
| Sequence | The version number of a record, carried on every event, so receivers can drop older ones. |
| Correlation id | The id shared by every history line and event caused by one incoming change (`inbox:<number>`). |
| Shadow mode | CILS decides what it would change but writes nothing, so its decisions can be checked first. |
| Regular comparison (reconciliation) | A scheduled check of both tools that repairs anything missed. Designed, not built. |
| Extensions | Tool data with no shared meaning, kept under `extensions.<tool>.<field>` and marked unstable. |
| Schema version | The version of our shared words, on every answer and event (`1.0`). Adding is a minor step; changing or removing is a new major version. |
| Time limit (deadline) | The most time a piece of work may take. Set where the work starts, and only shorter inside it. |

## 5. Rules and catalogue ids

| Id | Meaning |
| --- | --- |
| `LC-ORG-01` | A company's stage: customer if any deal is won, opportunity if any deal is open, otherwise the stage Marketing gave. Worked out again every time. |
| `LC-GUARD-01` | HubSpot may set stages only up to marketing qualified; higher stages come only from Salesforce deals. |
| EC-01 to EC-63 | Edge cases, each marked Built (with its test) or Designed. See the reference, section A. |
| D1 to D22 | Outages of CILS or its dependencies, and why nothing is lost. See the reference, section B. |
| F1 to F8 | Flows from start to finish. F1 (a deal is won) is built. See the reference, section D. |

## 6. Stored statuses

**Inbox (incoming changes)**

| Status | Meaning |
| --- | --- |
| `received` | Saved, not yet picked up |
| `processing` | A worker is applying it |
| `applied` | Applied |
| `skipped` | Deliberately not applied; the detail says why (stale, echo, no change, not linked, unknown value) |
| `needs_review` | Waiting for a data steward |
| `failed` | Failed every attempt; parked for a person |

**Outbox (outgoing work)**

| Status | Meaning |
| --- | --- |
| `pending` | Waiting to be sent, possibly until a retry time |
| `processing` | A worker is sending it |
| `done` | The tool or the event bus confirmed it |
| `needs_review` | Not sent, because a person must decide first (for example, two matching companies) |
| `dead` | Parked for a person (dead letter) |

**Outbox kinds:** `set_lifecycle` writes a stage to a tool; `publish_event` sends an event.

## 7. History actions

Each line in a record's history (`GET /v1/records/{id}/history`) has one of these actions.

| Action | Meaning |
| --- | --- |
| `seeded` | Loaded by the initial (demo) load |
| `deal_changed` | A deal change was applied |
| `lifecycle_changed` | The stage changed; `rule_id` says which rule |
| `lifecycle_unchanged` | The rule was checked and the stage stayed the same |
| `skipped_stale` | Ignored: older than what we have |
| `skipped_echo` | Ignored: our own change coming back |
| `skipped_no_change` | Ignored: same as the value we have |
| `marketing_signal_accepted` | HubSpot set a stage it is allowed to set; kept as Marketing's signal |
| `conflict_reasserted` | HubSpot set a stage it may not set; the correct stage was written back |
| `unknown_vendor_value` | A value we do not recognise; nothing changed, raw value kept |
| `identity_linked` | A Salesforce or HubSpot record was linked to ours |
| `needs_review` | A review case was opened |
| `written_to_vendor` | A write to a tool succeeded |
| `retry_scheduled` | A write failed in a way worth retrying; the next try time is recorded |
| `paused_daily_limit` | The tool's daily allowance is used up; trying again later |
| `dead_lettered` | Parked for a person |
| `event_published` | An event was sent |

**Result column:** `applied`, `skipped`, `unchanged`, `conflict`, `done`, `pending`, `dead`, `needs_review`, or a match result from section 8.

## 8. Decisions and outcomes

| Value | Meaning |
| --- | --- |
| Ownership decision `stale`, `echo`, `no_change`, `accept`, `conflict` | What the conflict rule decided about an incoming lifecycle value |
| Match `already_linked` | Already linked; identity is not decided again |
| Match `matched_by_domain` | Exactly one HubSpot company has this domain |
| Match `created` | No company had this domain, so CILS created one (by our id) |
| Match `ambiguous` | Two or more companies have this domain: review case |
| Match `no_match_key` | The company has no usable domain: review case |
| Match `link_conflict` | The record is already linked to a different company: review case |
| Review kind `unknown_organization` | A deal's parent company is not linked to any of ours |
| Reason `deal_won`, `deal_opened`, `marketing_signal`, `deals_all_lost`, `initial_load` | Why a stage is what it is, stored with the stage |

## 9. Error kinds

Each adapter turns every tool error into one of these, so the rules never see an HTTP status.

| Kind | Typical cause | What CILS does |
| --- | --- | --- |
| Rate limited | HubSpot 429 | Retry with backoff and jitter |
| Daily limit | HubSpot daily 429, Salesforce 403 `REQUEST_LIMIT_EXCEEDED` | Pause and try later; never give up |
| Unavailable | 5xx, network down | Retry with backoff; park after the attempt limit |
| Timeout | No answer in time; the tool may have saved it | Retry, safely, because writes are by our id |
| Invalid | The tool rejected the data | Park for a person at once |
| Not found | The record does not exist | Park for a person at once |
| Duplicate | The record is already linked to another company | Review case |
| Auth | Credentials revoked or wrong | Park at once (stopping calls and paging is designed) |
| Unknown enum | A value outside our shared words | Change nothing; keep the raw value |

## 10. Ids and keys

| Format | Meaning |
| --- | --- |
| `org_…`, `deal_…`, `per_…`, `evt_…` | Our own ids for an organization, a deal, a person (designed) and an event |
| `inbox:<number>` | Correlation id: the inbox row that caused the work |
| `salesforce:<EventUuid>` | Dedupe key of a Salesforce change |
| `hubspot:<portal>:<subscription>:<event>:<object>:<time>` | Dedupe key of a HubSpot notification |
| `set_lifecycle:<org>:<tool>:v<version>` | Idempotency key of a stage write |
| `reassert:<org>:<tool>:<source version>` | Idempotency key of a write-back after a HubSpot change |
| `event:<EventType>:<subject>:v<version>` | Idempotency key of an event |

## 11. API and events

| Name | Meaning |
| --- | --- |
| `GET /v1/organizations/{id}` | Who a company is and its stage, in shared words only |
| `GET /v1/records/{id}/history` | Every decision about a record |
| `GET /v1/records/{id}/explain` | One sentence answering "why is this field different in that tool?" |
| `GET /v1/health/sync` | Waiting work by status, and open review cases |
| `POST /v1/intake/{system}` | Where Salesforce (`salesforce`) and HubSpot (`hubspot`) send changes. Answers 202: saved, processed in the background |
| `/v1/dev/...` | Development only: view the fake HubSpot and script its failures (`rate_limited`, `daily_limit`, `server_error`, `timeout_after_commit`, `unauthorized`) |
| `CustomerLifecycleChanged` | Event: a company's stage changed |
| `DealWon` | Event: a deal was won |
| `request_id` | The id on every error answer, to find it in the logs |

## 12. Code

| Name | Meaning |
| --- | --- |
| `domain` | The centre: business rules as methods, and the list of every contract between layers. Imports nothing else of ours. |
| `domain/repository.go` | Everything the job steps may ask of storage and of the tools |
| `domain/usecase.go` | Everything the web and worker layer may ask of the job steps |
| `delivery` | How work comes in: `http` (web requests) and `worker` (background loops). Time limits start here. |
| `usecase` | The steps of each job: `intake` (receive), `inbound` (apply), `outbound` (send), `identity` (match), `query` (answer questions) |
| `repository` | Storage (`syncstore` for Postgres, `memstore` in memory) and adapters (`salesforce`, `hubspot`, `eventlog`) |
| `app` | Connects the real pieces; the only place that knows them all |
| `usecasetest` | Shared fakes for the job-step tests |
| Fake | A hand-written stand-in for Salesforce, HubSpot or storage, used in tests and the demo |
| Build tag `postgres` / `integration` | Switches on the Postgres driver / the tests that need a real Postgres |

## 13. Settings (config/development.json)

| Key | Meaning |
| --- | --- |
| `env` | `development` loads demo data and the `/v1/dev` addresses |
| `http.addr`, `http.request_timeout` | Port, and the time limit for one web request |
| `http.read_header_timeout`, `http.shutdown_timeout` | Time allowed to receive a request's headers, and to finish open requests when stopping |
| `store.driver` | `postgres` or `memory` |
| `store.postgres_dsn`, `store.max_open_conns` | Where the database is (overridden by `CILS_POSTGRES_DSN`), and how many connections the app may open |
| `store.query_timeout`, `store.tx_timeout` | Time limit for one SQL statement, and for one transaction |
| `hubspot.call_timeout`, `hubspot.fake_latency` | Time limit for one HubSpot call, and how slow the fake HubSpot pretends to be |
| `worker.poll_interval`, `worker.job_timeout` | How often workers look for work, and the time limit for one job |
| `worker.inbox_lease`, `worker.outbox_lease` | How long a claimed item stays hidden from other workers |
| `worker.outbox_batch_size` | How many outgoing items one job sends |
| `retry.base_delay`, `retry.max_delay`, `retry.max_attempts` | First retry wait, longest retry wait, and attempts before parking |
| `PG_PORT` (Makefile) | The port Postgres uses on your machine, if 5432 is taken |

## 14. Salesforce and HubSpot words

These appear only in the adapters and this list.

| Word | Meaning |
| --- | --- |
| Salesforce Account, Contact, Lead, Opportunity | Their records for a company, a person (two kinds) and a deal |
| Change notification (CDC) | Salesforce's message that a record changed; kept 72 hours |
| `EventUuid` | Salesforce's unique id for one change notification |
| `CILS_Id__c` | The field in Salesforce that holds our id |
| HubSpot company, contact | Their records for a company and a person |
| Webhook | HubSpot's notification that a record changed; retried 10 times over 24 hours |
| Portal | One HubSpot account |
| `cils_id` | The property in HubSpot that holds our id |
| `lifecyclestage` | HubSpot's stage field; through the API it only moves forward, so going back is "clear, then set" |
| `hs_merged_object_ids` | The old ids HubSpot keeps after a merge |
| 429, 403, 5xx | "Slow down", "forbidden" (Salesforce also uses it for "daily allowance used up"), and server errors |

# CILS reference (optional reading)

This is the detail behind [DESIGN.md](../DESIGN.md): every edge case, what happens when something is down, the time limits, the step-by-step flows, the vendor facts with sources, and the open questions. The words used here are explained in DESIGN.md under "Words we use".

**Built** means the code handles it and the named test proves it. **Designed** means it is worked out here but not in the Part B code.

## A. Edge cases

### A.1 Messages arriving twice, late or out of order

| ID | What happens | What CILS does | Status |
| --- | --- | --- | --- |
| EC-01 | The same message arrives twice, even at the same moment | The inbox has a unique key per message, so the second copy changes nothing | Built: `intake.TestAccept`, `memstore.TestInsertInboxDeduplicates`, `TestIntegrationConcurrentDuplicateDelivery`, sql_check |
| EC-02 | The same change arrives twice by different routes (a notification and the regular comparison) | Its version is not newer, so it is skipped | Built: `inbound.TestProcessNext` |
| EC-03 | Changes to one record arrive in the wrong order | The older one is stale and is skipped | Built: `inbound.TestProcessNext`, `domain.TestJudgeMarketingLifecycle` |
| EC-04 | HubSpot tells us about the change we just made (an echo) | It equals what we last wrote, so it is skipped and there is no loop | Built: `domain.TestJudgeMarketingLifecycle`, `inbound.TestProcessNext` |
| EC-05 | The same echo on the Salesforce side | Our calls are labelled so Salesforce reports them as coming from CILS | Designed |
| EC-06 | A newer change arrives while an older one for the same company is still being retried | Changes to one company are applied one at a time; holding the newer one back until the older one finishes is designed | Partly built: `TestIntegrationParallelClaimsAreDistinct` |
| EC-07 | A message that fails every time | Marked as failed after a set number of attempts, so it cannot block the queue | Built: `inbound.TestProcessNext` |
| EC-08 | Someone updates 50,000 records at once | Bulk work goes to the lowest priority, similar changes are combined, and the budget is respected; lifecycle updates are not delayed | Designed (priorities exist in the outbox) |
| EC-09 | Two forms filled in with the same new email within a second | One Person is created; the second fill becomes an update | Designed (Person is not in the code) |
| EC-10, EC-11 | Salesforce says "something changed" without the details, or "too many changes to list" | Read the record again, or compare all records of that kind | Designed |
| EC-12 | A flood of HubSpot notifications | Say "received" as soon as each is saved, and process later | Built: receiving and processing are separate |

### A.2 When Salesforce or HubSpot fails

| ID | What happens | What CILS does | Status |
| --- | --- | --- | --- |
| EC-13 | A create call times out, but the tool actually saved the record | The retry is "create or update by our id", so no duplicate | Built: `hubspot.TestUpsertTimeoutAfterCommit`, `identity.TestResolveMarketingOrganization` |
| EC-14 | HubSpot says "slow down" (429) | Wait a little longer each time, with a random spread, then succeed | Built: `domain.TestNextStep`, `outbound.TestDispatchBatch`, `app.TestEndToEnd` |
| EC-15 | HubSpot's daily allowance is used up | Wait until it resets; never give up | Built: `domain.TestNextStep` |
| EC-16 | Salesforce's daily allowance is used up (it answers 403, not 429) | Treated as "allowance used up", not as "forbidden" | Designed (the code does not call Salesforce) |
| EC-17 | A server error keeps happening | After the attempt limit, park it for a person and alert; it can be run again | Built: `domain.TestNextStep`, `outbound.TestDispatchBatch` |
| EC-18 | The tool rejects the data as invalid | Park it for a person straight away, with the reason | Built: `domain.TestNextStep`, `domain.TestIsPermanent` |
| EC-19 | Credentials are revoked | Park it straight away; stopping all calls and paging someone is designed | Partly built: `domain.TestIsPermanent` |
| EC-20, EC-21 | CILS is down longer than HubSpot keeps retrying (24 hours) or Salesforce keeps notifications (72 hours) | The regular comparison repairs the gap | Designed |
| EC-22 | Some writes succeed and some fail | Each write is its own outbox item and is retried on its own | Built |
| EC-23 | Moving a HubSpot stage down is interrupted between its two steps ("clear", then "set") | Continue at the second step; the comparison flags an empty stage | Designed (the two steps themselves are built: `hubspot.TestSetLifecycleStage`) |

### A.3 Recognising the same company or person

| ID | What happens | What CILS does | Status |
| --- | --- | --- | --- |
| EC-24 | Two HubSpot companies have the same web domain | A review case for a person; nothing is written | Built: `domain.TestClassifyCandidates`, `identity.TestResolveMarketingOrganization`, `app.TestEndToEnd` |
| EC-25 | The domain is a free email provider (gmail.com) | Never used to recognise a company | Built: `canonical.TestNormalizeDomain` |
| EC-26 | The company has no domain | No automatic match; a person decides | Built: `identity.TestResolveMarketingOrganization` |
| EC-27, EC-28 | One email on both a Salesforce Lead and a Contact; shared addresses like info@ | A written tie-break rule, otherwise a person decides; shared addresses only match an existing link | Designed |
| EC-29, EC-30 | A person's email changes; a person moves to another company | The link is kept; a new employer means a new Person unless a person links them | Designed |
| EC-31, EC-32 | Records are merged in Salesforce or HubSpot (HubSpot gives the merged record a new id) | Move the links to the surviving record, and announce the merge | Designed |
| EC-33 | A record is already linked to a different company | Never moved quietly: a review case | Built: `memstore.TestTxSaveLinkAndOutboxKeys`, sql_check |
| EC-34 | A person decides a review case | The waiting work continues, in order | Designed (the next thing to build) |
| EC-35 | Another team uses an id that was merged away | The answer says which id it was merged into | Designed |

### A.4 Who wins, and lifecycle

| ID | What happens | What CILS does | Status |
| --- | --- | --- | --- |
| EC-36 | A won deal whose company is not known | A review case; the stage does not change | Built: `inbound.TestProcessNext` |
| EC-37 | A marketer creates a deal in HubSpot | Not imported, because Salesforce owns deals; reported weekly | Designed |
| EC-38, EC-43 | A marketer sets "customer" by hand in HubSpot | A conflict: CILS writes the right stage back and records why | Built: `domain.TestJudgeMarketingLifecycle`, `inbound.TestProcessNext`, `app.TestEndToEnd` |
| EC-39 | Different fields edited in each tool | Each field has its own owner, so both edits are kept | Designed (the code only syncs the lifecycle stage) |
| EC-40 to EC-42 | A record is deleted, a person asks to be erased, a deleted record is restored | Marked inactive; erased in both tools, keeping only a scrambled fingerprint; made active again | Designed |
| EC-44 | A won deal is reopened and there is no other won deal | The stage is recalculated and goes down; HubSpot is updated by "clear", then "set" | Built: `domain.TestDeriveStage`, `hubspot.TestFakeRejectsBackwardWithoutClear` |
| EC-45 | A company has won, lost and open deals at the same time | Customer, because any won deal counts | Built: `domain.TestDeriveStage` |
| EC-46, EC-47 | A HubSpot automation keeps overwriting a field; a sales rep records an unsubscribe | Stop writing back after 3 times an hour and open a review case; the strictest permission wins | Designed |
| EC-48 | A value we do not know (for example a custom stage) | Nothing changes; the raw value is kept and recorded | Built: `inbound.TestProcessNext`, both `TestDecodeChanges` |
| EC-49 | A Salesforce admin renames the won stage | Still counted as won, because we read the stage's "won" flag, not its name | Built: `salesforce.TestMapDealStage` |
| EC-63 | A deal is moved to another company | Both companies are recalculated in the same step | Built: `inbound.TestProcessNext` |

### A.5 Setup and day-to-day running

| ID | What happens | What CILS does | Status |
| --- | --- | --- | --- |
| EC-51 to EC-54 | A mapped field is deleted; test data reaches production; the old script still writes; a fake notification is sent | A daily field check; every message checked against the right environment; a check before go-live; signature check | Designed |
| EC-55, EC-56 | A sales owner email we do not know; amounts in different currencies | Not written, and recorded; amount kept with its currency, never converted | Designed (the money type is built) |
| EC-57, EC-58 | A big backlog after an outage floods the tool; notifications stop arriving | Send the backlog at a steady pace, by priority; alert when it is too quiet and switch to asking for changes | Designed |
| EC-59 | Two workers pick up the same company | Only one can work on it at a time | Built: `TestIntegrationParallelClaimsAreDistinct`, sql_check |
| EC-60 to EC-62 | A Salesforce org move; a team rebuilds after the bus deleted old events; a person reverses a link | Repeats spotted by `EventUuid`; full read through the API; unlink, with history | Designed |
| Crash | A worker stops in the middle | Its claim on the work expires, and another worker safely redoes it | Built: `memstore.TestClaimInboxLease`, `TestIntegrationCrashRecovery` |
| Rollback | One step of a database transaction fails | Nothing is half-saved | Built: `memstore.TestWithinTxRollsBack`, `TestIntegrationRollback` |

## B. When CILS or something it depends on is down

The rule behind every row: a tool is only told "received" after the change is saved in the inbox, and a write or event only leaves the outbox after the receiver confirms it. A crash in between leaves the work waiting, never lost, and doing it again is safe.

| # | What is down | Why nothing is lost | How it recovers |
| --- | --- | --- | --- |
| D1 | The part that receives HubSpot notifications | HubSpot retries 10 times over 24 hours | The retries arrive; after more than 24 hours, the comparison repairs the gap |
| D2 | The part that receives Salesforce notifications | Salesforce keeps them 72 hours; we save our position only after saving the change | Continue from the saved position; after more than 72 hours, compare everything |
| D3, D4 | The workers that apply changes or send writes | The work stays in the inbox or outbox; claims expire | Catch up in order, at a steady pace, so the backlog does not cause "slow down" storms |
| D5 | The regular comparison | Nothing is lost now, but the risk grows | The next run covers the gap |
| D6 | The API | Syncing keeps running | Other teams retry |
| D7, D8 | The database is down or full | We answer "try later", so the tools keep their messages and retry; a standby copy has every saved change | Switch to the standby; the tools send again |
| D9, D10 | The event bus, or a team that receives events | Events wait in the outbox; the bus keeps events for 7 days | Events are sent in order per record; receivers skip repeats by event id |
| D11 to D13 | A tool's API is down, or its allowance is used up | The outbox holds the writes; bulk work waits first | Stop calling for a while, then catch up by priority |
| D14, D15 | Both tools, or the network, are down | Each tool keeps its own data | The API answers with the last known state and its time; catch up later |
| D16, D17 | The password store is down; credentials are revoked | Credentials already loaded keep working; a credential error stops calls at once | Replace the credentials, then send the waiting work |
| D18 | Two workers on one company (one was paused past its lease) | The row lock makes the second wait; it then sees the change is not newer and skips it as stale | Nothing to do |
| D19 | A bad release writes wrong values | The history has the before and after of every field | Roll back, re-apply the right values, compare |
| D20 | Nobody looks at the review cases | The waiting work is kept, in order | An alert to RevOps after 2 working days |
| D21 | A whole data centre region is lost | Backups in another region (the links and history cannot be rebuilt from the tools) | Restore, then catch up and compare |
| D22 | A server's clock is wrong | We never compare server clocks: only versions from the same tool, and the database's own time | Nothing to do |

During any outage, Sales and Marketing keep working in their own tools; only the updates between tools are late. `GET /v1/health/sync` shows that, so nobody types data in twice by hand.

## C. Time limits (config/development.json)

| Setting | Where it is applied | What it limits | Rule |
| --- | --- | --- | --- |
| `http.request_timeout` 3s | When a web request comes in | One request | Everything the request does must fit inside it |
| `worker.job_timeout` 6s | When a background worker picks up work | One change, or one batch of writes | The database step and the calls to tools must fit inside it |
| `store.tx_timeout` 2s | Each database transaction | One transaction | Must fit inside the job |
| `store.query_timeout` 1s | Each database query | One SQL statement | Must fit inside the request or transaction |
| `hubspot.call_timeout` 2s | Each call to HubSpot | One call | Must fit inside the job, with time left to record the result |
| `worker.*_lease` 30s | When a worker claims work | How long other workers leave it alone | Longer than the job |

The service refuses to start if these rules are broken. One deliberate exception: after a call to HubSpot runs out of time, the result is still recorded, using its own separate 2-second limit, so the item never sits unexplained until its claim expires.

## D. Flows from start to finish

**F1 A deal is won (built):**
1. Salesforce sends a change notification, and it is saved in the inbox, keyed by `EventUuid`.
2. The adapter reads the stage's "won" flag and turns it into our shared words.
3. In one database step, CILS locks the company, checks the version, saves the deal, works out the stage with LC-ORG-01, records it in the history, and queues the follow-up work.
4. The sender finds the HubSpot company (by link, then by domain, otherwise "create or update by our id"), writes "customer", and announces `CustomerLifecycleChanged` and `DealWon`.
5. HubSpot then notifies us of our own write, and CILS ignores it.

![Closed-won flow](diagrams/closed_won.png)

**Designed flows:**
- **F2 New lead to Sales:** a HubSpot contact is matched by email. At hand-off (marketing qualified), CILS creates a Salesforce Lead with "create or update by our id", and the link survives when Sales converts the Lead.
- **F3 Unsubscribe:** highest priority; the strictest answer wins; written to the other tool.
- **F4 HubSpot merge:** move the links to the surviving record; merge the two People unless they are linked to different Salesforce records.
- **F5 First load and switch-over:**
  1. Export both tools.
  2. Do a trial match and produce a report.
  3. A person goes through the unclear cases.
  4. Write our ids into both tools.
  5. Run two weeks of shadow mode.
  6. Switch the old script off, and switch writing on one priority at a time.
- **F6 Regular comparison:** read what changed since last time, compare, and put any differences into the inbox like any other change.
- **F7 Running a parked item again:** once the cause is fixed, the item goes back through the inbox; the stale and no-change rules stop anything already out of date.
- **F8 Another team registers a person:** `POST /v1/people` with an `Idempotency-Key`; the person is matched by email, then created in HubSpot.

## E. Vendor facts

Checked on 10 December 2026 against vendor documentation.

| Fact | Source |
| --- | --- |
| Salesforce Enterprise daily API allowance: 100,000 plus an amount per licence, over a rolling 24 hours | [Salesforce API limits](https://developer.salesforce.com/docs/platform/salesforce-app-limits-cheatsheet/guide/salesforce-app-limits-platform-api.html) |
| When the daily allowance is used up, calls fail with error 403 REQUEST_LIMIT_EXCEEDED | [Salesforce API usage](https://developer.salesforce.com/blogs/2024/11/api-limits-and-monitoring-your-api-usage) |
| Change notifications are kept 72 hours; the position marker is not unique after an org move; `EventUuid` is unique | [Event durability](https://developer.salesforce.com/docs/platform/pub-sub-api/guide/event-message-durability.html) |
| "Gap" and "overflow" notifications carry no field data | [Gap events](https://developer.salesforce.com/docs/platform/change-data-capture/guide/cdc-other-events-gap.html) |
| HubSpot: 100 or 190 calls per 10 seconds per app; 250,000 to 1,000,000 per day, shared; error 429 above that | [HubSpot usage guidelines](https://developers.hubspot.com/docs/developer-tooling/platform/usage-guidelines) |
| HubSpot retries notifications up to 10 times over 24 hours | [Webhook retries](https://developers.hubspot.com/changelog/2018-12-10-updated-webhook-retry-logic) |
| Through the API, HubSpot's lifecycle stage only moves forward; to go back, clear it first | [Lifecycle stages](https://knowledge.hubspot.com/records/use-lifecycle-stages) |
| A HubSpot merge creates a new record id and keeps the old ids in `hs_merged_object_ids` | [Merge changes](https://developers.hubspot.com/changelog/updated-merge-functionality-for-crm-objects-including-contacts-and-companies) |
| HubSpot does not remove duplicate companies created through the API, even with the same domain | [Deduplication](https://knowledge.hubspot.com/records/deduplication-of-records) |
| Salesforce opportunity stages carry "closed" and "won" flags (to confirm in Salesforce's object reference during the build) | [OpportunityStage schema](https://cdn.cdata.com/help/HFN/cis/pg_table-opportunitystage.htm) |

## F. Open questions for the review

1. Which Salesforce and HubSpot editions, and how many licences? They decide the API allowance.
2. How many changes per day, and at the busiest time, for each kind of record?
3. Should HubSpot's setting that copies a company's stage to its contacts be switched off?
4. Should hand-off happen at "lead" (as the brief says) or at "marketing qualified" (which protects Sales' time and the API allowance)?
5. Should a reopened won deal move the company back down? (The rule says yes.)
6. Who answers the review cases, and how fast?
7. Which of the old script's undocumented fixes become written rules, and which are dropped?
8. What does Legal require when someone asks to be erased from both tools?

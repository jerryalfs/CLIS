# DESIGN: Customer Identity and Lifecycle Sync (CILS)

Sales works in Salesforce; Marketing works in HubSpot. A patched script copies data between them. It creates duplicates, leaves the lifecycle stage wrong after a deal is won, has no rule for whose edit wins, loses changes silently, and makes every other team build its own connection. CILS replaces it with one Packaged Business Capability (PBC): one service that owns one business job end to end, with one owner, one set of shared words, and one agreed way for other teams to use it.

The Part B code builds the won-deal flow end to end, including every rule in sections 2 and 6 for the lifecycle stage; anything marked *(designed)* is not built yet. Optional detail (every edge case with the test that proves it, outages, flows, time limits, vendor sources) is in [docs/reference.md](docs/reference.md).

![System context](docs/diagrams/context.png)

## Words we use

The most common words are below. Every other name used in the app (statuses, history actions, ids, settings) is in [docs/glossary.md](docs/glossary.md).

| Word | Plain meaning |
| --- | --- |
| PBC (Packaged Business Capability) | One business job (here: who a customer is, and their stage) packaged with its own rules, data, owner and contract. Defined by the job, not by technical size, so it is not just another microservice. |
| Hand-off | The moment a company or person also gets a record in Salesforce. Before it Marketing's data wins; after it, Sales' data wins. |
| Canonical | Our own shared words and record shapes, whichever tool the data came from. |
| Adapter | The code that translates between one tool's words and ours. |
| Inbox / outbox | Where every incoming change is saved before we act on it / where every pending write and announcement waits until it succeeds. |
| Safe to repeat | Doing it twice has the same result as doing it once (*idempotent*). |
| Stale / echo | A change older than one we have seen / our own change coming back to us. |
| Conflict | A tool that is not the owner changed a field; we put the owner's value back and record it. |
| Review case | A question we will not guess, such as two companies with one web domain; a person in RevOps decides. |
| Parked for a person | A failure no retry can fix; it waits with its error until someone fixes the cause (a *dead letter*). |
| Shadow mode | CILS decides what it would change but writes nothing, so we can compare before switching writing on. |
| Rate limit | The most calls a tool accepts in a period; above it, the tool says "slow down". |

## 1. What the capability is

**Customer Identity and Lifecycle Sync.** How a business user would say it: "It makes sure Sales and Marketing see the same companies and people, with no duplicates, and the same lifecycle stage, decided by rules we agreed on. When a deal is won in Salesforce, the company shows as a Customer in HubSpot within minutes. Any other team can ask it who a customer is without touching Salesforce or HubSpot."

**Not part of it:** campaigns, lead scoring and routing; quotes, forecasting and revenue reports; activities, emails and attachments; marketing analytics; merging duplicate records automatically (CILS finds them and sends them to a person); billing (section 8 shows how billing would join later).

## 2. Who owns what

Every field has exactly one owner. The owner changes at hand-off.

| Data | Owner | Why |
| --- | --- | --- |
| Company and person details (name, domain or email, title, phone) | HubSpot before hand-off, Salesforce after | Marketing finds them first; Sales keeps them up to date after |
| Permission to send marketing email | HubSpot; an opt-out from any tool wins | The strictest answer must stick |
| First source and campaign | HubSpot; others only read it | Marketing measures campaigns with it |
| Deals (stage, amount, close date, result) | Salesforce only | Revenue has one source of truth |
| Lifecycle stage | CILS, from facts in both tools | Neither tool sees everything |
| Links between matching records | CILS | Nobody else can keep that list |

**When the tools disagree,** CILS checks each field in this order:
1. Older than a version we have: **stale**, ignore it.
2. The value CILS itself last wrote (**echo**), or the value we already have: ignore it.
3. From the owner: apply it.
4. The field is empty: any tool may fill it.
5. Anything else is a **conflict**: CILS writes the owner's value back and records why.

Versions are only compared within one tool, never across two tools' clocks. For the lifecycle stage, steps 3 and 4 are replaced by LC-GUARD-01 below, because CILS owns that field.

**Lifecycle rules:**
- **LC-ORG-01:** *customer* if any deal is won, *opportunity* if any deal is open, otherwise the stage Marketing gave. Worked out again each time, so it goes back down if a won deal reopens.
- **LC-GUARD-01:** HubSpot users may set stages only up to *marketing qualified*; higher stages come only from Salesforce deals.

**Least sure:** today Marketing Ops set any stage by hand in HubSpot. With CILS they can still set Subscriber, Lead and Marketing qualified, but not Sales qualified, Opportunity or Customer: those come only from deals in Salesforce. To make this safe, for the first two weeks CILS changes nothing and only reports what it would have changed, and we go through that list with Marketing Ops. After that, every change CILS makes shows in the record's history with the reason.

## 3. Shared words and record shapes

### Glossary

Each row shows how the teams use the word today (our assumption, to confirm in the first workshop), and the one meaning we propose.

| Word | Today | Our proposal |
| --- | --- | --- |
| Organization | Sales says "Account", Marketing says "Company" | **Organization**: a company we sell to, recognised by its web domain |
| Person | Salesforce splits people into Leads and Contacts | **Person**: one human, recognised by work email |
| Lead | To Sales, a record to work on; to Marketing, someone interested | Only a stage: showed interest beyond subscribing |
| Qualified | Each team means something different | Always **Marketing qualified** (Marketing thinks ready) or **Sales qualified** (Sales accepted) |
| Deal | Salesforce says "Opportunity", HubSpot says "Deal" | **Deal**: one sales opportunity, with amount, close date and result |
| Customer | To Sales, a won deal; to Finance, someone paying | **Customer**: at least one won deal. **Paying customer** is added when billing joins |
| Account | A company to Sales, a target list to Marketing, a login to Product | Not used, because it meant three things |

### Record shapes

CILS makes its own ids (`org_`, `per_`, `deal_` plus random characters); the tools' ids live only in the list of links. The code covers Organization and Deal; Person is designed.

```
Organization  id, display_name, primary_domain, lifecycle{stage, changed_at, reason{code, rule_id, evidence}},
              status, extensions, version
Person        id, email, names, job_title, phone, organization_id, sales_engagement, marketing_consent,
              original_source, lifecycle, status, extensions, version
Deal          id, organization_id, name, amount{minor_units, currency}, stage, outcome, version
LifecycleStage  subscriber < lead < marketing_qualified < sales_qualified < opportunity < customer < advocate; other
DealStage       discovery, qualification, solution, proposal, negotiation, closed_won, closed_lost, unclassified
DealOutcome     open, won, lost        (the lifecycle uses the result, never the stage name)
```

Every list of allowed values can grow, so other teams must accept values they do not know yet.

### How fields map between the tools

**L** = information lost, **A** = meaning not exactly the same, one way = flows in one direction only.

| Ours | Salesforce | HubSpot | What to know |
| --- | --- | --- | --- |
| organization id | `CILS_Id__c` | `cils_id` | Creates are "create or update by our id", so a retry never duplicates |
| display_name, primary_domain | `Name`, `Website` | `name`, `domain` | **L, A**: a full website address is cut to the domain |
| lifecycle stage | `Lifecycle_Stage__c` (one way; reps cannot edit it) | `lifecyclestage` (`marketingqualifiedlead`, `evangelist` renamed) | An unknown custom stage changes nothing; raw value kept |
| deal result | the stage's "closed" and "won" flags | not written | A renamed or custom won stage still counts as won |
| deal stage | three Salesforce stages become one of ours | proposal is `decisionmakerboughtin`, negotiation is `contractsent` | **L**: three stages become one; **A**: meanings differ a little; unknown names become `unclassified` |
| permission to email | `HasOptedOutOfEmail` | `hs_email_optout` | **L**: "false" cannot tell "said yes" from "never asked", so "false" never changes permission |
| original source | `LeadSource` (one way out: 12 channels become 5) | `hs_analytics_source` (one way in) | **L** |

### Changing the shared words over time

- **Adding is safe:** a new optional field or allowed value breaks nobody, because everyone accepts unknown values.
- **Changing or removing is a new version:** it ships as `/v2`, runs beside v1 for at least 6 months, and v1 is switched off only when nobody uses it.
- **Who approves:** the CILS tech lead plus the Sales Ops and Marketing Ops leads, who must both agree, with data governance for personal data. The build rejects a breaking change *(designed)*.
- **Extra fields:** tool data with no shared meaning goes into `extensions.<tool>.<field>`, marked unstable, and no rule depends on it. It becomes a shared field when two teams need it and both Ops leads agree what it means.

## 4. How other teams use it

**API**, in our shared words only. Every answer other teams read carries its schema version. Writes from other teams take an `Idempotency-Key` *(designed)*; deliveries from the tools are de-duplicated by their own message key.

| Address | What it is for | Who uses it |
| --- | --- | --- |
| `GET /v1/organizations/{id}`; `?domain=` and `GET /v1/people?email=` *(designed)* | Who someone is and their lifecycle stage | Any internal team |
| `GET /v1/records/{id}/history`, `/explain?field=&system=` | Every decision; "why is this field different there?" | Operators, Ops admins |
| `GET /v1/health/sync` | Waiting work and open questions | Operators |
| `POST /v1/intake/{system}` | Where the tools send their changes | Salesforce, HubSpot |
| `/v1/match-reviews`, `/v1/dead-letters/{id}/replay` | A person decides a review case or reruns a parked item (designed) | RevOps, operators |

**Events (announcements):** `CustomerLifecycleChanged` and `DealWon` (built); `DealLost`, `OrganizationRegistered`, `IdentitiesMerged`, `MarketingConsentChanged`, and for operators `SyncConflictDetected` and `MatchReviewRequested` *(designed)*. Each carries its own id, the record it is about and that record's version, and its data in our shared words. An event may arrive twice, but events about one record arrive in order, so receivers skip ids and versions they have already seen.

**What CILS listens to:** Salesforce deal change notifications and HubSpot company stage changes (built); Salesforce company, contact and lead changes, HubSpot merges and privacy deletions, and a regular comparison of both tools *(designed)*.

**Proof other teams never see the tools:** no answer or event contains a Salesforce or HubSpot id or field name, and a test stops the build if one reaches the shared model or the business logic. A second marketing tool means a new adapter and no change for anyone using CILS.

## 5. What data it keeps

- **The list of links** between matching records: it cannot be rebuilt from the tools once people have made decisions about it.
- **Copies of companies and deals,** for quick answers and to spot changes.
- **Per field,** the last version seen and last value written (how stale changes and echoes are spotted).
- **The lifecycle history, the inbox and outbox, a permanent history of every decision, review cases and parked items.**

**Not kept:** activities, notes, attachments, quotes, full copies of the tools' records, passwords. CILS is the source of truth only for the links and the lifecycle stage; for other fields it keeps a copy of the owner's value. Raw tool messages are deleted after 14 days, and a privacy deletion keeps only a scrambled fingerprint, so an old message cannot bring the person back *(both designed)*.

## 6. When things go wrong

| We promise | We do not promise |
| --- | --- |
| Nothing lost without a trace: every change ends done, skipped with a reason, waiting for a person, or parked, and can be looked up | Exactly once: a message may arrive twice, and handling it again is safe |
| Running again never duplicates or applies a change twice | Real time (goal: 95% of lifecycle changes within 5 minutes) |
| Changes to one record are applied in order | Order across different records |
| An unclear match is never guessed | That people type data correctly |

- **Safe to repeat, in three layers:**
  1. Each incoming change has a unique inbox key (Salesforce `EventUuid`; for HubSpot, account, subscription, event, record and time), so a second copy is ignored.
  2. A version check per tool ignores anything older than what we have.
  3. Writes are "create or update by our id", so retrying after a timeout cannot make a duplicate.
- **Order:** one change per company at a time; older versions are skipped.
- **Retries:** adapters sort tool errors into kinds. "Slow down" or "unavailable": retry, waiting longer each time with a random spread. "Daily allowance used up": pause and try again later, never give up (the code re-checks after the longest retry wait; production would wait for the tool's reset time). Invalid data, bad credentials, "not found", or too many failed attempts: park it for a person and alert.
- **Rate limits are shared** with other integrations, so CILS keeps its own budget. HubSpot allows 100 or 190 calls per 10 seconds per app plus a shared daily cap. Salesforce's 24-hour allowance covers the whole company and, when used up, answers 403, not 429. Work is claimed in priority order, so bulk work waits first; a call budget per tool is *(designed)*.
- **Partial failure:** each write to each tool is its own outbox item, saved in the same step as the decision. Running anything again goes back through the inbox, so all these rules still apply.
- **Repair** *(designed)*: a regular comparison fixes anything missed for longer than the tools keep their messages (Salesforce 72 hours; HubSpot retries for 24 hours).
- **When CILS or a dependency is down:** a tool is told "received" only after the change is saved, and a pending write is removed only after the tool confirms it. A crash leaves work waiting, never lost (reference, D1 to D22).
- **Time limits** start where the work starts (request 3s, background job 6s) and only get shorter inside it (transaction 2s, query 1s, tool call 2s). They live in one config file; the service refuses to start if an inner limit is longer than its outer one.
- **How an operator finds out:** the health address (waiting work, open questions); every history line and event about one change shares a correlation id; the history and explain addresses answer "why is this contact different in HubSpot?" in one request; and alerts *(designed)* on anything parked over 15 minutes, lifecycle more than 15 minutes late, over 85% of an API allowance, any credential error, and differences found by the comparison.

## 7. Why one capability, and not something else

| Option | What we gain | What we lose |
| --- | --- | --- |
| Improve the current script | Cheapest now | The cause stays: no shared words, owner, contract or failure plan; connections multiply with each tool |
| Integration platform (MuleSoft, Workato) | Ready connectors, retries, monitoring | Rules hidden in flows that are hard to test; model bends to the connectors; cost per task; flows, not a stable contract |
| Many small services | Each part scales alone | Identity, owners and stages change together; splitting adds network failures mid-step |
| **One capability (recommended)** | One owner, one set of words, one contract; rules tested as code; tools can be replaced | A service to run, and the agreement work up front |

**What would change my mind:**
- A platform team that already tests its flows as code: our model and contracts could sit on their platform.
- Sales and Marketing cannot agree owners: a people problem no design fixes.
- Identity becomes a whole-company question (support, billing, product): identity becomes its own capability.

## 8. How it grows

**Adding a third tool (billing):**
1. It gets its own adapter, with the same interfaces.
2. Billing's "customer" record maps to our **Organization**, not the Customer stage; the mapping says so, because the words clash.
3. Subscriptions become a neutral **Agreement** record (term, recurring amount, status).
4. Lifecycle gains `former_customer` and a yes/no `has_active_agreement` (Finance's "paying customer").

All are additions, so nobody breaks and our words never bend toward one tool.

**At 100 times today's volume, what struggles first:**
1. Salesforce's daily allowance (batch, combine changes, answer reads from CILS).
2. HubSpot's 10-second limit (batch calls).
3. One won deal updating thousands of contacts (send in chunks).
4. Busy companies queueing, since one company's changes apply one at a time.
5. History and inbox tables growing (monthly partitions, scheduled clean-up).
6. The cost of the regular comparison.

## Assumptions

- Work email and web domain are good enough to recognise people and companies. Anything unclear always goes to a person.
- Both Ops teams sign the ownership table, and every other writer is switched off: the old script, HubSpot's own Salesforce connector, and HubSpot's copying of a company's stage to its contacts.
- Volume fits the tools' shared API allowances; shadow mode measures it before switch-over.

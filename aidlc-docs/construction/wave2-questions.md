# Wave 2 questions: U2 Loki spike and manual filters

Status: **OPEN. Wave 2 does not start until the blockers in section A are answered.**
Source: `tasks.md` (Wave 2, Open Decisions and Gates), `_decisions-design.md` verification checklist V-01 to V-07, `stage2-actors-constraints-assumptions.md` section 6.
How to answer: write in the **Answer** column or send the answer to the AI; the AI records it in `audit.md`. **Never paste a token, password or real customer value.** Name the environment variable or secret instead.

## A. Blockers (needed before task C.1, the Loki spike, can run)

| ID | Question | Why it matters | Who answers | How to find out | Answer |
|---|---|---|---|---|---|
| W2-01 | **V-01 Loki access path.** (a) In Grafana, Connections > Data sources > Loki: what is the URL, the auth method (none, basic, bearer, OAuth) and any custom headers such as `X-Scope-OrgID`? (b) What Loki service names and ports exist in the cluster? (c) What are `auth_enabled` and `gateway.enabled`? (d) From the machine that will run the finder, what HTTP status do `/ready` and `/loki/api/v1/labels` return with and without credentials? | Decides the connector's auth settings and whether we need a proxy in front of Loki (risk RK-002: Loki may be open to anyone with a route) | DevOps (Hadi Septian); backup William Tanardi | Checklist steps a to d in `stage2-actors-constraints-assumptions.md` section 6 | |
| W2-02 | **Network route.** Which machine runs the spike (a team laptop?) and can it reach the BCAS UAT Loki directly, or is a VPN or outbound rule needed? | Laptops are the only hosts in this phase. No route means no spike | DevOps; Albert Rafer to test | Call `/ready` from that machine | |
| W2-03 | **Read-only access approval for BCAS UAT.** Who approves, what credential type will the finder use (none / basic / bearer / header), what is the **environment variable name** holding it on each laptop, and does it expire? Options: (1) no credential, network-limited only (current assumption, G-04); (2) a gateway credential; (3) another way | The finder must be allowed to query. The approval is also recorded on the Source_Binding screen (DevOps account id and lead name) | Yosia Alvin and DevOps | Decision, then record on the Sources page | |
| W2-04 | **V-02 Loki version and API behavior.** What Loki version runs? Do `query_range`, `labels`, `label values`, `limit`, `direction` and the tenant header behave as documented for that version? | Fixes the final query form and the multi-value filter form (`loki_direction`) | DevOps, Developers | `GET /loki/api/v1/status/buildinfo` and trial calls during the spike | |
| W2-05 | **V-03 Where identifiers live.** For BCAS UAT and RC, do CIF, account number, hashcard and request ID appear only inside log lines, never as labels? | Line filters are slower than label selectors. Wrong answer means wrong query design and result caps | DevOps | Look at a few real streams and the label list | |
| W2-06 | **V-04 Environment-to-label mapping.** Which labels and values separate BCAS UAT from RC (for example `cluster`, `project_name`)? Please send the full list of common labels. | This is the content of the BCAS Source_Binding. A wrong mapping returns the wrong environment or nothing | DevOps | `GET /loki/api/v1/labels` and `/label/<name>/values` | |
| W2-07 | **V-07 Loki retention** per environment (UAT, RC). | Sets the upper bound for the search window and the "older than retention" message | DevOps | Loki config `retention_period` or the compactor settings | |
| W2-08 | **RC logs in Loki.** Does Fluent Bit ship RC logs to Loki the same way as UAT? (assumption AS-05) | The pilot uses UAT first and RC within the pilot. Not needed for the first spike run, but cheap to answer at the same time | DevOps | Query one RC stream | |
| W2-09 | **The RQ-05 acceptance request.** Which request will QA use to prove Wave 2: time window, identifier type and value (a synthetic one), business feature, and the service you expect to see? Who is the QA that runs it? | Acceptance for U2 is "QA searches the RQ-05 request against BCAS UAT Loki and sees chips, a bounded window in WIB, and results or nothing found" | QA (Bimas Nugraha) with the BA | Pick one real-looking case from the chat sample, with the identifier replaced by a test value | |
| W2-10 | **Load on the UAT Loki.** The spike will send read-only queries with a 30 s timeout and at most 2 at once. Is that acceptable to DevOps, or should it be lower, and at what hours? | Protects the shared UAT Loki while testers use it | DevOps | Agreement | |
| W2-11 | **Due dates** for W2-01 to W2-10. The plan left due dates open until task execution (TD-13); the brief asks for an owner and a date for every open blocker | Without dates Wave 2 has no start | Yosia Alvin | Decision | |
| W2-12 | **Who works on what.** Group C (backend: spike, query builder, connector, search API) and Group D (frontend: filter chips, results list). Who is the lead for each, and who from DevOps supports the spike? | Two groups can work in parallel on separate laptops | Yosia Alvin | Decision. Proposal: Albert Rafer for C, Michael Christian for D | |

## B. Parameters the AI will use unless you change them
These are proposals from `design.md`. The spike measures real latency and then the values are set. Reply "ok" or give new numbers.

| ID | Parameter | Proposed | Your answer |
|---|---|---|---|
| W2-P1 | Window when the user gives an exact time | plus or minus 5 minutes | |
| W2-P2 | Window when the time is approximate | plus or minus 30 minutes | |
| W2-P3 | Maximum range (never beyond Loki retention) | 24 hours | |
| W2-P4 | Result cap per search | 500 lines | |
| W2-P5 | Loki query timeout / concurrent searches per source | 30 s / 2 | |
| W2-P6 | Times shown to users | WIB (UTC+07:00); sent to Loki in UTC | |

## C. Not needed for Wave 2 (do not chase yet)

| Item | Needed for |
|---|---|
| V-05 request-id or traceparent propagation | Wave 5 (cross-service linking) |
| V-06 pod logs in Loki | Wave 5 (Kubernetes source) |
| V-08 database engine and tables, D-03 database limits | Wave 5 (database source) |
| V-10 masked raw-log sample | Wave 3 (simplified view) |
| Inference VM and model | Wave 5 (natural-language search) |
| Audit retention value, 3-month chat export and ping count (MET-01) | Pilot start |
| Proxy, TLS, deploy to the internal server, roll back and rotate-secrets runbooks | Before the pilot |
| Pre-pilot tasks: review of setup commands (A-162), upgrade of dev tools (A-174) | Before the pilot |

## D. What happens after you answer
1. The AI records every answer in `audit.md` and updates the gate table.
2. Task C.1 (spike) runs first. Its results amend `design.md` through a versioned change entry, and the parameters in section B are re-set.
3. Tasks C.2 (query builder, connector, search API) and D.1 (filter UI) follow, with Pact contracts for the new endpoints and an E2E test for the RQ-05 path.
4. Evidence goes into `aidlc-docs/construction/wave2-closeout.md` in the same format as Wave 1.

**Parallel heads-up:** W2-01, W2-04 to W2-08 are all done by DevOps on the Loki side and need no repo access. W2-09 (QA and BA) and W2-12 (Yosia) can happen in parallel with them. Nothing here needs a commit or push.

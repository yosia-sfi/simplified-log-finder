# Wave 2 questions: U2 Loki spike and manual filters

Status: **Wave 2 gates closed 2026-12-17 (V-01 answered, read-only access approved, transport decided). Wave 2 is open. Remaining items in section J do not block the start.**
Source: `tasks.md` (Wave 2, Open Decisions and Gates), `_decisions-design.md` verification checklist V-01 to V-07, `stage2-actors-constraints-assumptions.md` section 6.
How to answer: write in the **Answer** column or send the answer to the AI; the AI records it in `audit.md`. **Never paste a token, password or real customer value.** Name the environment variable or secret instead.

## A. Blockers (needed before task C.1, the Loki spike, can run)

| ID | Question | Why it matters | Who answers | How to find out | Answer |
|---|---|---|---|---|---|
| W2-01 | **V-01 Loki access path.** (a) In Grafana, Connections > Data sources > Loki: what is the URL, the auth method (none, basic, bearer, OAuth) and any custom headers such as `X-Scope-OrgID`? (b) What Loki service names and ports exist in the cluster? (c) What are `auth_enabled` and `gateway.enabled`? (d) From the machine that will run the finder, what HTTP status do `/ready` and `/loki/api/v1/labels` return with and without credentials? | Decides the connector's auth settings and whether we need a proxy in front of Loki (risk RK-002: Loki may be open to anyone with a route) | DevOps (Hadi Septian); backup William Tanardi | Checklist steps a to d in `stage2-actors-constraints-assumptions.md` section 6 | (a) https://grafana-bcas-dev.soluix.ai/, No Auth, no custom headers. (b) ces-monitoring           loki-backend                                                     ClusterIP      172.20.255.183   <none>                                                                               3100/TCP,9095/TCP                                                                     406d
ces-monitoring           loki-backend-headless                                            ClusterIP      None             <none>                                                                               3100/TCP,9095/TCP                                                                     406d
ces-monitoring           loki-canary                                                      ClusterIP      172.20.104.236   <none>                                                                               3500/TCP                                                                              532d
ces-monitoring           loki-chunks-cache                                                ClusterIP      None             <none>                                                                               11211/TCP,9150/TCP                                                                    532d
ces-monitoring           loki-gateway                                                     ClusterIP      172.20.62.80     <none>                                                                               80/TCP                                                                                532d
ces-monitoring           loki-memberlist                                                  ClusterIP      None             <none>                                                                               7946/TCP                                                                              532d
ces-monitoring           loki-query-scheduler-discovery                                   ClusterIP      None             <none>                                                                               3100/TCP,9095/TCP                                                                     406d
ces-monitoring           loki-read                                                        ClusterIP      172.20.194.220   <none>                                                                               3100/TCP,9095/TCP                                                                     406d
ces-monitoring           loki-read-headless                                               ClusterIP      None             <none>                                                                               3100/TCP,9095/TCP                                                                     406d
ces-monitoring           loki-results-cache                                               ClusterIP      None             <none>                                                                               11211/TCP,9150/TCP                                                                    532d
ces-monitoring           loki-write                                                       ClusterIP      172.20.178.131   <none>                                                                               3100/TCP,9095/TCP                                                                     406d
ces-monitoring           loki-write-headless                                              ClusterIP      None             <none>                                                                               3100/TCP,9095/TCP                                                                     406d. (c) USER-SUPPLIED VALUES:
backend:
  persistence:
    enableStatefulSetAutoDeletePVC: true
    size: 20Gi
    storageClass: gp2
  replicas: 2
  resources:
    limits:
      cpu: 1000m
      memory: 2Gi
    requests:
      cpu: 250m
      memory: 500Mi
chunksCache:
  allocatedMemory: 500
deploymentMode: SimpleScalable
loki:
  auth_enabled: false
  commonConfig:
    replication_factor: 2
  compactor:
    delete_request_store: s3
    retention_delete_delay: 2h
    retention_delete_worker_count: 150
    retention_enabled: true
    working_directory: /var/loki/compactor
  image:
    registry: docker.io
    repository: grafana/loki
    tag: 3.4.2
  ingester:
    chunk_encoding: snappy
  limits_config:
    allow_structured_metadata: true
    ingestion_burst_size_mb: 100
    ingestion_rate_mb: 50
    max_chunks_per_query: 100000
    max_concurrent_tail_requests: 50
    max_entries_limit_per_query: 5000
    max_query_length: 48h
    max_query_parallelism: 16
    per_stream_rate_limit: 25MB
    per_stream_rate_limit_burst: 50MB
    query_timeout: 5m
    reject_old_samples: true
    reject_old_samples_max_age: 720h
    retention_period: 168h
    split_queries_by_interval: 10m
    volume_enabled: true
  pattern_ingester:
    enabled: false
  querier:
    max_concurrent: 8
  schemaConfig:
    configs:
    - from: "2025-06-01"
      index:
        period: 24h
        prefix: loki_index_
      object_store: s3
      schema: v13
      store: tsdb
  storage:
    bucketNames:
      admin: dev-loki-admin-ces-monitoring
      chunks: dev-loki-chunks-ces-monitoring
      ruler: dev-loki-ruler-ces-monitoring
    s3:
      insecure: false
      region: ap-southeast-3
    type: s3
  storage_config:
    aws:
      bucketnames: dev-loki-chunks-ces-monitoring
      region: ap-southeast-3
      s3forcepathstyle: false
    tsdb_shipper:
      active_index_directory: /var/loki/index
      cache_location: /var/loki/index_cache
      cache_ttl: 24h
minio:
  enabled: false
read:
  replicas: 3
  resources:
    limits:
      cpu: 1000m
      memory: 2Gi
    requests:
      cpu: 250m
      memory: 500Mi
serviceAccount:
  create: false
  name: loki
singleBinary:
  replicas: 0
write:
  persistence:
    enableStatefulSetAutoDeletePVC: true
    size: 20Gi
    storageClass: gp2
  replicas: 2
  resources:
    limits:
      cpu: 1000m
      memory: 2Gi
    requests:
      cpu: 250m
      memory: 500Mi. (d) 404 & 200|
| W2-02 | **Network route.** Which machine runs the spike (a team laptop?) and can it reach the BCAS UAT Loki directly, or is a VPN or outbound rule needed? | Laptops are the only hosts in this phase. No route means no spike | DevOps; Albert Rafer to test | Call `/ready` from that machine | no VPN needed, and all team laptop can access (only of UAT and RC envi) |
| W2-03 | **Read-only access approval for BCAS UAT.** Who approves, what credential type will the finder use (none / basic / bearer / header), what is the **environment variable name** holding it on each laptop, and does it expire? Options: (1) no credential, network-limited only (current assumption, G-04); (2) a gateway credential; (3) another way | The finder must be allowed to query. The approval is also recorded on the Source_Binding screen (DevOps account id and lead name) | Yosia Alvin and DevOps | Decision, then record on the Sources page | for UAT envi access approval by Yosia, no authentication, env var BCAS_STAGING_TOKEN, no expiration |
| W2-04 | **V-02 Loki version and API behavior.** What Loki version runs? Do `query_range`, `labels`, `label values`, `limit`, `direction` and the tenant header behave as documented for that version? | Fixes the final query form and the multi-value filter form (`loki_direction`) | DevOps, Developers | `GET /loki/api/v1/status/buildinfo` and trial calls during the spike |3.4.2 |
| W2-05 | **V-03 Where identifiers live.** For BCAS UAT and RC, do CIF, account number, hashcard and request ID appear only inside log lines, never as labels? | Line filters are slower than label selectors. Wrong answer means wrong query design and result caps | DevOps | Look at a few real streams and the label list | yes|
| W2-06 | **V-04 Environment-to-label mapping.** Which labels and values separate BCAS UAT from RC (for example `cluster`, `project_name`)? Please send the full list of common labels. | This is the content of the BCAS Source_Binding. A wrong mapping returns the wrong environment or nothing | DevOps | `GET /loki/api/v1/labels` and `/label/<name>/values` | different name space & access: https://grafana-bcas-dev.soluix.ai & https://grafana-bcas-rc.soluix.ai|
| W2-07 | **V-07 Loki retention** per environment (UAT, RC). | Sets the upper bound for the search window and the "older than retention" message | DevOps | Loki config `retention_period` or the compactor settings | 7 days|
| W2-08 | **RC logs in Loki.** Does Fluent Bit ship RC logs to Loki the same way as UAT? (assumption AS-05) | The pilot uses UAT first and RC within the pilot. Not needed for the first spike run, but cheap to answer at the same time | DevOps | Query one RC stream | yes|
| W2-09 | **The RQ-05 acceptance request.** Which request will QA use to prove Wave 2: time window, identifier type and value (a synthetic one), business feature, and the service you expect to see? Who is the QA that runs it? | Acceptance for U2 is "QA searches the RQ-05 request against BCAS UAT Loki and sees chips, a bounded window in WIB, and results or nothing found" | QA (Bimas Nugraha) with the BA | Pick one real-looking case from the chat sample, with the identifier replaced by a test value |time window Nov 2026 - Dec 2026, CIF, Transfer feature, Loki & K9s, Bimas |
| W2-10 | **Load on the UAT Loki.** The spike will send read-only queries with a 30 s timeout and at most 2 at once. Is that acceptable to DevOps, or should it be lower, and at what hours? | Protects the shared UAT Loki while testers use it | DevOps | Agreement |can follow recommendation |
| W2-11 | **Due dates** for W2-01 to W2-10. The plan left due dates open until task execution (TD-13); the brief asks for an owner and a date for every open blocker | Without dates Wave 2 has no start | Yosia Alvin | Decision | 17 Dec 2026 |
| W2-12 | **Who works on what.** Group C (backend: spike, query builder, connector, search API) and Group D (frontend: filter chips, results list). Who is the lead for each, and who from DevOps supports the spike? | Two groups can work in parallel on separate laptops | Yosia Alvin | Decision. Proposal: Albert Rafer for C, Michael Christian for D | Albert Rafer for C, Michael Christian for D |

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

## E. AI review of the answers (2026-12-16): what is settled and four follow-ups

### What the answers tell us (settled)
| Fact | Source | Effect on the design |
|---|---|---|
| Loki 3.4.2, simple-scalable mode, `auth_enabled: false` (no tenant header needed), no custom headers | W2-01, W2-04 | Connector needs no tenant header. Risk RK-002 is now a verified fact: Loki has no authentication, so the Finder is the only control point |
| Retention 168 h (**7 days**) in the dev Loki; RC logs are shipped too | W2-07, W2-08 | Searches older than 7 days return nothing. Our 24 h maximum range fits |
| Loki limits: max query length 48 h, max 5,000 entries per query, query timeout 5 min, 10-minute query splitting | Helm values pasted in W2-01 | Our defaults (24 h, 500 lines, 30 s) all fit inside them. A 24 h query is split into about 144 pieces, so narrow windows will be faster |
| Identifiers appear inside log lines only | W2-05 | Line filters, as designed |
| UAT and RC are separate (different namespaces, different Grafana addresses) | W2-06 | One Source_Binding per environment, which the design already supports |
| Laptops reach UAT and RC without a VPN | W2-02 | The spike can run from a team laptop |
| Read-only access for UAT approved by Yosia, no authentication | W2-03 | Record the approval on the Sources page |
| Load: 2 queries at a time, 30 s timeout accepted | W2-10 | Used as is |
| Due date 17 Dec 2026; Albert Rafer leads Group C, Michael Christian leads Group D; QA is Bimas | W2-09, W2-11, W2-12 | Recorded |
| W2-P1 to W2-P6 left blank | Section B | Treated as "ok": defaults used (they fit Loki's limits) |

### Follow-up questions
| ID | Question | Why it matters | Who | Answer |
|---|---|---|---|---|
| **W2-13** | **What exact address should the Finder call for Loki?** Today the answers give Grafana's addresses (`grafana-bcas-dev...`, `grafana-bcas-rc...`) and ClusterIP services, which only work inside the cluster. For UAT and for RC: which address, called from a team laptop, makes `<address>/loki/api/v1/labels` return 200? Also, in W2-01 (d) `404 & 200`: which call was 404 (`/ready` or `/labels`) and which address was tested? | The Source_Binding needs this address. The spike cannot start without it. Asking Grafana's proxy instead needs a Grafana login or token, which changes the access design | DevOps (Hadi Septian) with Albert Rafer | From a team laptop run the two calls below and paste only the status codes and the address | 404 ready, 200 labels|
| W2-14 | W2-03 says "no authentication" but names a variable `BCAS_STAGING_TOKEN`. Is any credential needed? If yes, what is it for and what are the names for UAT and RC (the word STAGING does not match UAT)? If no, we leave the secret name empty | A token that is not needed should not exist. A token that is needed must have its own name per environment | Yosia Alvin, DevOps | Decision | still need to login to grafana dashboard, the usual username and passoword |
| W2-15 | **The acceptance request cannot be a time window of Nov to Dec 2026.** Loki keeps only 7 days and the maximum search window is 24 hours. Please give one concrete request: the exact date and time (within the last 7 days when QA runs it), a test CIF value that really appears in UAT logs, the exact business term for "Transfer", and the service you expect to see. Suggestion: QA makes one transfer in UAT shortly before the test and writes down the time and CIF. K9s is for pod logs (Wave 5), so QA may use it only to double-check | Acceptance for Wave 2 is run against real logs | QA (Bimas Nugraha) with the BA | QA notes the values |within the last 7 days when QA runs it |
| W2-16 | Please confirm which address belongs to which environment: is `grafana-bcas-dev` the **UAT** Grafana and `grafana-bcas-rc` the **RC** one? Who from DevOps supports the spike (part of W2-12 that was not answered)? | A wrong environment mapping returns the wrong logs | DevOps, Yosia Alvin | yes correct| |

Commands for W2-13, run from a team laptop in PowerShell. Replace `<address>` with the Loki address you are asked about. Do not add any token to the call:
```powershell
curl.exe -s -o NUL -w "ready: %{http_code}
" https://grafana-bcas-dev.soluix.ai/ready
curl.exe -s -o NUL -w "labels: %{http_code}
" https://grafana-bcas-dev.soluix.ai/api/datasources/proxy/uid/cf0lz11739b7ke/loki/api/v1/labels?start=<now-5m>&end=<now>
```

**Note on this file:** the pasted Helm values contain internal names (buckets, region, service addresses) but no secrets. The repository is private by decision RK-001, so this is acceptable. Do not share the file outside the team.

## F. Second AI review (2026-12-16): answers to section E and what is still open

### What your answers show
| Answer | What it means |
|---|---|
| W2-13: the address is `https://grafana-bcas-dev.soluix.ai/api/datasources/proxy/uid/cf0lz11739b7ke` plus `/loki/api/v1/...`. `/ready` gave 404 and `/labels` gave 200 | The only way laptops reach Loki today is **through Grafana's data source proxy**. Loki itself is not exposed (the services are ClusterIP). A 404 on `/ready` is normal, because `/ready` belongs to Loki, not Grafana |
| W2-14: "still need to login to grafana dashboard, the usual username and password" | Grafana has a login. Whether the data source proxy needs it is not yet clear (W2-18) |
| W2-16: dev Grafana is UAT and RC Grafana is RC | Confirmed |
| W2-15: "within the last 7 days when QA runs it" | Right rule, but the concrete values are still missing (see table) |

### Why this needs a decision
The approved design says **"the Finder does not call Grafana in the MVP"** (`design.md` line 104 and the integration table). Using Grafana's proxy as the road to Loki is a change to that sentence. It needs a versioned amendment of `design.md` and your approval. The Source_Binding model itself needs no change: its address, authentication type and secret name fit this case.

### Open items
| ID | Question or decision | Blocks | Who | Answer |
|---|---|---|---|---|
| **W2-17** | **How should the Finder reach Loki?** (1) **Through Grafana's data source proxy, with a read-only Grafana service-account token per environment (Viewer role). Recommended for the laptop phase:** works today from every laptop, needs no change by DevOps. Cost: the Finder then depends on Grafana being up and on its login settings; the design sentence above is amended; revisit before the pilot. (2) Ask DevOps to expose the Loki gateway directly to laptops and later the internal server (network-limited). Cleaner and matches the approved design, but needs DevOps work and delays the spike. (3) `kubectl port-forward` on each machine: needs cluster access for every tester. Not recommended | Spike C.1 | Yosia Alvin, DevOps | 1|
| **W2-18** | When `/labels` returned 200, was the call made with `curl.exe` and **no login, no cookie, no token**? If yes, Grafana lets anyone with a route read that data source, so no token is needed for UAT (and that is itself a finding for DevOps). If you were logged in or used a browser, DevOps must create the service-account token and give its secret name, for example `BCAS_UAT_GRAFANA_TOKEN` | Spike C.1 | DevOps (Hadi) with Albert | only login to grafana|
| W2-15 (still open) | Needed before the **acceptance run**, not before starting: the business term for "Transfer" and the service you expect to see. QA then makes one transfer in UAT inside the last 7 days and writes down date, time and CIF | Acceptance of Wave 2 | Bimas Nugraha with the BA | |
| W2-16 (half open) | Who from DevOps supports the spike? Unless you say otherwise I assume Hadi Septian | Spike C.1 | Yosia Alvin |Hadi Septian |
| W2-19 | Same check for **RC**: its data source uid and the status of the same two calls on `grafana-bcas-rc.soluix.ai`. Not needed for the first spike; needed before the RC binding is enabled | RC enablement | DevOps | same|

Run for W2-18, from a team laptop, with nothing added. Replace the uid if needed:
```powershell
curl.exe -s -w "
HTTP %{http_code}
" "https://grafana-bcas-dev.soluix.ai/api/datasources/proxy/uid/cf0lz11739b7ke/loki/api/v1/labels"
```
"HTTP 200" with a list of label names means no login is needed. "HTTP 401" means a token or login is needed. Paste only the HTTP code.

### Section G: after your answers (2026-12-16)
Settled: W2-17 = option 1 (design.md 1.0c written), W2-18 = Grafana needs a login, W2-16 = Hadi Septian.
| ID | Question | Blocks | Who | Answer |
|---|---|---|---|---|
| **W2-20** | Please create a **Viewer service account in the UAT Grafana** (grafana-bcas-dev) with a token, and tell Albert the token **through a safe channel, not in this file**. Name for the variable on each laptop: `BCAS_UAT_GRAFANA_TOKEN` (RC later: `BCAS_RC_GRAFANA_TOKEN`). Please do not use the shared username and password for the Finder. Confirm the account can read the Loki data source and nothing else | Spike C.1 | DevOps (Hadi Septian) | |
| W2-15 | Still open: business term for "Transfer" and the service you expect, for the acceptance run | Acceptance, not start | Bimas, BA |Transfer H2H, ces-middleware |
| W2-19 | "same" does not give the RC data source uid. Needed before the RC binding is enabled | RC enablement | DevOps | |

### Section H: proposal to use Loki directly, no token and no network limit (2026-12-17)
You said Loki and Grafana are already reachable publicly and asked whether the Finder can use option 2 of W2-17 with no token and no network restriction. **On hold:** W2-20 (token) waits for the answers below. The decision W2-17 and `design.md` 1.0c are unchanged until you confirm.
| ID | Question | Why it matters | Who | Answer |
|---|---|---|---|---|
| **W2-21** | **Is there a public address for Loki itself** (not Grafana's)? So far only Grafana's address is known, and the Loki services are ClusterIP. If yes: what is it for UAT, and does `<address>/loki/api/v1/labels` return 200 from a laptop with nothing added? | Option 2 calls Loki's own address. Without one, the only route is Grafana's proxy, which needs a login (W2-18) | DevOps (Hadi) | |
| **W2-22** | On that same address, is **writing** blocked? Run the empty push check below. `204` means anyone on the internet can add or fake log lines. `401`, `403` or `404` means writing is blocked. Are delete requests blocked too? | The Finder only reads, but with no authentication nothing stops other people from writing. Requirement 31.1 asks for read-only access | DevOps (Hadi) | |
| **W2-23** | Please confirm in writing that you accept the risk of a **public Loki with no authentication and no network limit** for UAT and RC during the laptop phase, with UAT and RC data synthetic (C-04). Or choose to restrict it by network before the pilot | This replaces the compensating control assumed in decision G-04 (network-limited) and risk RK-002 | Yosia Alvin | |

Check for W2-22 (an empty push writes nothing). Replace `<address>` with the Loki address:
```powershell
curl.exe -s -o NUL -w "push: %{http_code}
" -X POST -H "Content-Type: application/json" -d "{\"streams\":[]}" <address>/loki/api/v1/push
```

### Section I: the Loki addresses you gave, and what I could check (2026-12-17)
| Address | What I found |
|---|---|
| UAT: `http://loki-gateway.ces-monitoring.svc.cluster.local` | A cluster-internal name. It does **not resolve** from this laptop, and would not from any laptop or server outside the cluster |
| RC: `http://k8s-xipmonit-lokigate-...elb.ap-southeast-3.amazonaws.com:80` | Resolves to **private addresses** (10.31.x.x), so it is an internal load balancer, not on the public internet. No answer from this laptop (timeout, HTTP 000), which means this laptop has no route to it. Plain HTTP, no TLS |
**I could not verify "no authentication" from here.** Only a laptop on your network can. Please run [loki-access-check.ps1](loki-access-check.ps1) from a team laptop against the RC address and paste the output below. It sends no credentials, reads label names, and sends one empty push that writes nothing.

| ID | Question | Who | Answer |
|---|---|---|---|
| **W2-21 (updated)** | RC: run `.\loki-access-check.ps1 -BaseUrl "http://<RC address>" -Name RC` and paste the output | Albert Rafer or Hadi |== Loki check, 2026-12-17 10:31 ==
DNS k8s-xipmonit-lokigate-f15aa25df9-933bd03bfb66fe18.elb.ap-southeast-3.amazonaws.com: 10.31.41.175, 10.31.42.166, 10.31.41.122
GET /ready                                 HTTP 000
GET /loki/api/v1/labels                    HTTP 000
GET /loki/api/v1/status/buildinfo          HTTP 000
POST empty push (writes nothing)           HTTP 000
GET /loki/api/v1/delete (list only)        HTTP 000

How to read it:
 labels 200 with names        -> reading works with no login
 labels 401 or 403            -> a login or token is needed
 push 204                     -> ANYONE reaching this address can write fake log lines (tell DevOps)
 push 401, 403, 404, 405      -> writing is blocked
 delete 200 with a list       -> the delete API is reachable (tell DevOps)
 HTTP 000                     -> no route from this machine (timeout), not a Loki answer |
| **W2-24 (new)** | **UAT has no address that a laptop or the internal server can reach** (only a cluster-internal name). Choose: (a) DevOps gives UAT an internal load balancer like the RC one (cleanest, no token); (b) we keep Grafana's data source proxy for UAT only, with the token (W2-20); (c) the Finder runs inside the cluster (not in this phase) | You, DevOps |b |
| W2-23 (reworded) | Do you accept, for the laptop phase, a Loki with **no authentication reachable from the private network** (RC) and, for UAT, whichever choice you make in W2-24? | Yosia Alvin |Yes |

### Section J: result of your answers (2026-12-17)
| Answer | Result |
|---|---|
| W2-21: the RC check from a team laptop timed out on every call (HTTP 000) | Laptops have no route to the RC Loki address. RC is reached the same way as UAT: through its Grafana (design 1.0d) |
| W2-24 = (b) | UAT uses Grafana's data source proxy with a token. **W2-20 is no longer on hold** |
| W2-23 = yes | Risk RK-002 accepted for the laptop phase (Loki without authentication on the private network). Revisit at the pilot-start gate |

Remaining items (none blocks the start of Wave 2):
| ID | What | Blocks | Who | Answer |
|---|---|---|---|---|
| **W2-20** | Viewer service-account token in the UAT Grafana, sent to Albert through a safe channel. Variable `BCAS_UAT_GRAFANA_TOKEN`. One token per person with an expiry (30 to 90 days) is preferred | Only the live Loki calls in spike C.1 | Hadi Septian | |
| W2-19 | RC Grafana data source uid, and an RC token (`BCAS_RC_GRAFANA_TOKEN`) | RC binding only | Hadi Septian | |
| W2-15 | Business term for "Transfer" and the expected service; QA makes one UAT transfer within 7 days before the acceptance run | Wave 2 acceptance only | Bimas, BA | Transfer H2H, ces-middleware (answered in section G, 2026-12-17). Date, time in WIB and test CIF still to be noted by QA on the day of the run |

### Section K: after the W2-15 answer (2026-12-17)
Recorded: term "Transfer H2H", expected service `ces-middleware`.

**Gap found.** The Wave 2 acceptance (`tasks.md` U2) searches the RQ-05 request by time, identifier **and feature**. A feature chip holds a dictionary entry ID (`design.md` Filter_Set table: "must exist in the Project dictionary"). But the dictionary (API, "unconfirmed" state, screens) is built in Wave 3 (E.1, F.1). In Wave 2 there is no place to store "Transfer H2H → ces-middleware", so the feature part of the acceptance cannot pass as written.

| ID | Question | Why it matters | Who | Answer |
|---|---|---|---|---|
| **W2-25** | How does Wave 2 handle the feature filter? (1) **Recommended:** Wave 2 adds one seeded BCAS dictionary entry ("Transfer H2H" → `ces-middleware`, state "unconfirmed") through a migration or config, read-only. No dictionary API or screen until Wave 3. Small backend addition for Group C; D.1 shows the chip with "unconfirmed mapping" (Req 14.3). Needs a `tasks.md` addendum. (2) In Wave 2 a feature is typed as free text and becomes a message-text chip (Req 14.4). No new scope, but the search then looks for the words "Transfer H2H" inside log lines and will likely find nothing. (3) Remove the feature from the Wave 2 acceptance: time, CIF and Environment only. The feature is accepted in Wave 3 (E.1 step 0 reruns RQ-05 anyway). Needs a change to the U2 acceptance text. (4) Other | Without a decision the U2 acceptance cannot pass, and Step 0 cannot fix the `features[]` shape | Yosia Alvin, with Albert Rafer and Michael Christian |(1) |
| W2-26 | Two small checks on the W2-15 answer: (a) what does "H2H" stand for (host-to-host?), and which synonyms do testers type (for example "transfer h2h", "host to host")? (b) Is `ces-middleware` the `kubernetes_container_name` label, the `project_module` payload field, or both? | (a) Synonyms go into the dictionary entry. (b) Decides whether the mapping is a label selector (fast) or a line filter (slower) | Bimas with the BA; (b) can be checked in Grafana Explore or during spike C.1 | |
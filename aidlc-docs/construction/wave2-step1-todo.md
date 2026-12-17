# What turns `provider-verify` green (Group C, Step 1)

Date: 2026-12-17. Written from the contract on `main` (commit b0264f9, 36 interactions: 17 pass, 19 fail). For Albert Rafer. Group D's assumptions are in `wave2-log-group-d.md` (F-1, F-2, F-4, F-5, F-7, F-10); agree or correct them first, because the tests below follow them.

## 1. The 19 failing interactions
| Endpoint | Cases to satisfy |
|---|---|
| `POST /projects/{p}/filters/validate` | 200 valid; 422 `invalid_filter` (wrong CIF format, details field and expected); 403 in a Project the user has no grant for |
| `POST /projects/{p}/searches` | 200 with 3 lines; 200 nothing found; 200 more than the cap (`more_available`); 200 source timed out (`partial`); 409 `confirmation_required` (details with the proposed window); 422 `window_required`; 422 `missing_filters`; 422 `window_too_large`; 429 `source_busy`; 200 with a confirmed window; 403 in a Project without a grant |
| `GET /admin/projects/{p}/identifiers` | 200 list; 403 for a plain account |
| `POST /admin/projects/{p}/identifiers` | 201 created; 422 `invalid_input` for a bad pattern |
| `PATCH /admin/projects/{p}/identifiers/{id}` | 200 changed. The contract uses the example id `7a2d9e11-0000-4000-8000-0000000000c1`, which the verifier swaps for the real one, as it already does for Source_Binding |

## 2. Provider states to add in `backend/internal/api/pact_test.go` (`givenState`)
| State | What it must set up |
|---|---|
| `alice is signed in with uat membership in bcas` | Alice signed in, membership of bcas and uat, and an **enabled** Loki Source_Binding for uat with a fake connector |
| `a business admin is signed in` | A signed-in account with the business-admin role for bcas (same style as `an access admin is signed in`) |
| `an identifier cif exists in Project bcas` | One Identifier_Mapping row of type cif |
| `the loki source returns 3 lines` / `returns nothing` / `returns more than the cap` / `times out` | The fake connector answers accordingly |
| `the search window is vague and not confirmed` | Nothing extra: the request is what triggers the 409 |
| `the search window is larger than Max_Range` | Nothing extra: the request is what triggers the 422 |
| `two searches are already running` | The concurrency limit (2) is already used up |

## 3. The verifier must learn one more matching rule
The new contract uses the `regex` matcher 19 times (for example the WIB timestamps `+07:00`). `matchBody` in `pact_test.go` only handles `type` and `integer`, so a regex rule would be treated as an exact value and fail. Add `regex` (match the value against the pattern, as a string). `min` on arrays already works.

## 4. Smaller items
- `GET /session` should return `admin.identifiers` (true for the business-admin role), as the frontend hides the Identifiers link without it (F-10). Update `session_admin_test.go` and `backend/openapi/finder.yaml`.
- All times in responses must be WIB with `+07:00`.
- `lines[].source` must equal the name in `sources[]`.
- Log-hygiene test: it finds the new routes by itself. Make sure the search endpoints never write filter values or lines to the Finder's log.

## 5. How to check it yourself
```powershell
cd frontend; npm run test:pact          # writes the contract (needs Node)
cd ..\backend
go test ./internal/api -run TestProviderVerifiesFrontendPact -v -count=1
```
Done when all 36 pass, then `go test ./...` is green, then push the branch and open the pull request: `provider-verify` turns green and `pact-publish` and `pact-verification` run again.
# HTTP API

Everything the UI does goes through this API. Send the token as
`Authorization: Bearer <token>`. Errors are `{"error": "...", "code": "errors.*"}`,
translated into the request's language.

| Method | Path | What |
|---|---|---|
| GET | `/healthz` | liveness (no token) |
| GET | `/readyz` | readiness: the data folder is writable (no token) |
| GET | `/api/v1/info` | version, languages, upload limit (no token) |
| GET | `/api/v1/engines` | engines with translated titles and whether they can run here |
| GET | `/api/v1/servers` | Ollama servers, up or down, their models |
| GET | `/api/v1/stats` | jobs per status, queue |
| GET | `/api/v1/jobs` | jobs, newest first; `?engine=`, `?status=`, `?limit=` |
| POST | `/api/v1/jobs` | start a job (JSON, or multipart with a `file`) |
| GET | `/api/v1/jobs/{id}` | one job with its full result |
| POST | `/api/v1/jobs/{id}/cancel` | stop a queued or running job |
| DELETE | `/api/v1/jobs/{id}` | delete a finished job and its files |
| GET | `/api/v1/jobs/{id}/log` | the last 256 KiB of the job log |
| GET | `/api/v1/jobs/{id}/files/{path}` | download a report |

## Start a job

```bash
TOKEN=...   # your TERP_TOKEN
curl -s -X POST http://127.0.0.1:8080/api/v1/jobs \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"engine": "helm",
       "input": {"kind": "git", "url": "https://git.example.com/platform/charts.git", "ref": "main"},
       "options": {"min_severity": "medium"},
       "lang": "nl"}'
```

Upload a file:

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/jobs -H "Authorization: Bearer $TOKEN" \
  -F engine=fixplan -F 'options={"goal":"run on OpenShift"}' -F lang=de -F file=@app.log
```

## In a pipeline

Use the BIO check as a gate:

```bash
id=$(curl -s -X POST "$TERP/api/v1/jobs" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"engine\":\"bio\",\"input\":{\"kind\":\"git\",\"url\":\"$CI_REPOSITORY_URL\",\"ref\":\"$CI_COMMIT_REF_NAME\"},\"options\":{\"fail_on\":\"high\"}}" \
  | jq -r .id)
until s=$(curl -s "$TERP/api/v1/jobs/$id" -H "Authorization: Bearer $TOKEN" | jq -r .status); [ "$s" != queued ] && [ "$s" != running ]; do sleep 5; done
curl -s "$TERP/api/v1/jobs/$id" -H "Authorization: Bearer $TOKEN" | jq -e '.result.metrics.gate == "PASS"'
```

## Job result

```json
{
  "ok": true,
  "summary": "5 finding(s): 2 high, 2 medium, 1 low",
  "counts": {"critical": 0, "high": 2, "medium": 2, "low": 1, "info": 0},
  "findings": [
    {"rule": "AR001", "severity": "high", "message": "Hard-coded secret in 'db_password'",
     "file": "group_vars/all/main.yml", "line": 1, "suggestion": "Move it to ansible-vault"}
  ],
  "artifacts": ["ansreview/report.md", "ansreview/report.json", "ansreview/report.sarif"]
}
```

`plan` (fixplan), `answer` and `sources` (lorekeeper) and `metrics` (engine-specific
numbers) appear when the engine has them.

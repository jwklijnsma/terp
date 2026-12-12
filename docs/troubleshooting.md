# Troubleshooting

## An engine is greyed out

The card says why, e.g. `nmap is not installed`. In the image everything is there;
from source, install the missing tool. `terp doctor` lists the status of every engine
and every Ollama server.

## "No Ollama server answers"

The reviewers still run their rule-based checks; the model review is skipped. Check
`TERP_OLLAMA_SERVERS` and that the server is reachable **from the container**
(`docker exec terp curl -s http://192.168.1.20:11434/api/tags`). On Docker Desktop
and Podman, `host.docker.internal` reaches a server on the host.

## A job failed

Open the job and expand **Log**: it holds every command terp ran and the tool's own
output. Common causes:

| Error | Fix |
|---|---|
| `git clone failed` | the URL must be `https://` and reachable without credentials |
| `path ... is outside the repos folder` | give a path relative to `TERP_REPOS_DIR`; symlinks out of it are refused |
| `the unpacked archive is too big` | archives are capped at 2 GiB and 50,000 files |
| `stopped after the time limit` | raise `TERP_JOB_TIMEOUT`, or use fast mode / a smaller input |
| `interrupted: terp restarted` | terp stopped while the job ran; start it again |

## The page says "Sign in" again

The token lives in the browser tab only. A new tab, or a changed `TERP_TOKEN`, asks
for it again.

## Wrong language

Pick it in the menu at the top right; that choice wins over the browser's. Reports of
some tools are only in English and Dutch, see [Languages](usage/languages.md).

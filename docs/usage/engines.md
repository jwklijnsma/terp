# The engines

Every engine takes one kind of input, has a few options, and returns findings,
a plan or an answer, plus the original tool's reports to download.

![A finished review](../assets/job-findings.png)

## Inputs

| Input | Used by | Notes |
|---|---|---|
| **Upload** | review, BIO, fixplan, docpipe | `.zip`, `.tar.gz`, `.tgz`, `.tar` or one file. Archives are unpacked safely (no paths outside the folder, no symlinks, size and file-count limits). |
| **Git** | review, BIO, fixplan, docpipe | `https://` URLs only, cloned shallow. Optional branch or tag. |
| **Local path** | review, BIO, fixplan, docpipe | Relative to `TERP_REPOS_DIR`; symlinks out of it are refused. |
| **Text** | fixplan | Paste a log, a stack trace or a manifest. |
| **Question** | lorekeeper | Plain language. |
| **Pull request** | greenlight | GitHub or GitLab, `owner/name`, number. |
| **Networks** | labscout | CIDRs, at most a /16 each, at most 16. |
| **Scope** | pentest | A PenLocal-lite scope file. |

## Review

**Ansible review** runs ansreview: `ansible-lint`, the built-in AR checks (secrets,
`no_log`, `curl | sh`, TLS checks switched off...) and a review by your model.
**Helm review** runs helmreview: `helm lint`, HR checks on the rendered output and
a model review. Options: use the model, run the linter, lowest severity to report.

**BIO2 compliance check** tests Ansible, Helm charts and raw OpenShift manifests
against BIO2 control categories. terp detects what the input is. The gate verdict
(PASS/FAIL from the chosen severity) is in the summary and in *Details*.

!!! note
    The control categories are generic BIO2 categories, not the official measure
    numbers. Cross-check with the BIO documents before you call it an attestation.

## Fix

**Fix plan** takes anything — code, config, manifests, a log — and returns ordered
steps with what to do, commands and how to check. Give it a goal ("make it run on
OpenShift") for a better plan.

**Green light for a PR** reads why a pull or merge request is red and proposes a
verified fix. By default it only comments the diff; tick **push** to commit the fix
to the branch.

## Docs & knowledge

**Documentation** (docpipe) writes user documentation in the report language you
pick — also Frisian, German or French — from charts, manifests, playbooks or a repo.
**Fast mode** is on by default; **dry run** only scans.

**Ask the knowledge base** (lorekeeper) answers from what you indexed, with the
passages it used. Index with lorekeeper's own `lorekeeper index` (or its timer).

## Security

**Vulnerability board** (vulnboard) runs Trivy on every image in the cluster, groups
CVEs per base image and keeps history in `/data/state/vulnboard`, so trends and
MTTR work across jobs. Tick **demo data** to try it without a cluster.

**Pentest** (PenLocal-lite) has three modes:

| Mode | What happens | Needs |
|---|---|---|
| demo | the whole pipeline offline, with a mock brain | nothing |
| plan | a threat model; nothing is executed | a scope file, `TERP_ENABLE_PENTEST=true` |
| run | tools run against the targets in scope | a scope file, `TERP_ENABLE_PENTEST=true` |

Risky commands are never auto-approved by terp. Only test systems you are allowed
to test.

## Discover

**Network discovery** (labscout) scans the networks, identifies the software on each
host and writes a plan for monitoring and NetBox. Review the plan, then apply it
with labscout itself.

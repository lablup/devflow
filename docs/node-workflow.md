# Node workflow

`.github/workflows/node.yml` is a reusable workflow that runs one `kind: node` check: plan, one run per group, gate. Checks and plans are described in [`README.md`](../README.md).

## Calling

```yaml
name: test

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  web:
    uses: lablup/devflow/.github/workflows/node.yml@<commit>
    with:
      check: web
      scope: changed
```

- Pin the workflow to a commit. The `devflow` command is built from the same commit.
- It needs `contents: read` only and takes no secrets.
- Call a check only once in a run: the artifact names come from the check name.
- It uses `job.workflow_sha`, so it does not work on GitHub Enterprise Server.

## Inputs

| Input | Default | Content |
|---|---|---|
| `check` | required | check name in `.devflow.yaml`. It fails if the `kind` is not `node` |
| `prepare` | none | command run at the repository root after installing, before the targets (code generation, build) |
| `fetch-depth` | `1` | depth of the checkout, `0` for the full history |
| `env` | none | lines of `NAME=value`. They appear in logs, so give no secrets |
| `scope` | `all` | `changed` picks the tests by what a pull request changes. Runs that are not for a pull request always use `all`. Any other value fails the run |
| `node-version-file` | `.nvmrc` | file that names the Node version |
| `package-json-file` | `package.json` | file whose `packageManager` names the pnpm version. `pnpm install --frozen-lockfile` runs in its directory |
| `runs-on` | `ubuntu-latest` | runner label |
| `timeout-minutes` | `30` | timeout of each job |

## Jobs

| Job | Runs | Does |
|---|---|---|
| `plan` | always | runs `devflow plan`. A pull request reads `.devflow.yaml` of its base commit. Node is not installed |
| `run` | if there are groups | installs Node and pnpm, runs `prepare` and `devflow run` and uploads the results. A failed group does not stop the others |
| `gate` | always | runs `devflow gate` and writes its output to the job summary. It also fails without a plan, or if an earlier job failed or was cancelled |

- The check to require is `<name of the calling job> / gate`.
- If the base has no `.devflow.yaml`, the file of the pull request is read. If the base file lacks the check, planning fails, so a pull request that adds a check does not pass before it is merged.
- There are no pass records, so there is no `record` job.
- The pnpm store is cached by the hash of `pnpm-lock.yaml`. Only runs of the default branch save it.
- Do not call it on `pull_request_target`: it checks out the base, not the code of the pull request.

## Example

`.github/workflows/example-node.yml` calls `node.yml` with `scope: changed` and the check `example-react` of the root `.devflow.yaml` (`testdata/example-react`).

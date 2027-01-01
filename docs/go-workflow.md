# Go workflow

`.github/workflows/go.yml` is a reusable workflow that runs one check of `.devflow.yaml`: plan, one run per group, build, gate. Checks and plans are described in [`README.md`](../README.md).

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
  unit:
    uses: lablup/devflow/.github/workflows/go.yml@<commit>
    with:
      check: unit
      db-image: postgres:17
      env: |
        DATABASE_URL=postgres://postgres@localhost:5432/postgres?sslmode=disable
```

- Pin the workflow to a commit. The `devflow` command is built from the same commit.
- It needs `contents: read` only and takes no secrets.
- Call a check only once in a run: the artifact names come from the check name.
- It uses `job.workflow_sha`, so it does not work on GitHub Enterprise Server.

## Inputs

| Input | Default | Content |
|---|---|---|
| `check` | required | check name in `.devflow.yaml` |
| `prepare` | none | command run before planning, testing, building and compiling |
| `fetch-depth` | `1` | depth of the checkout, `0` for the full history |
| `test-command` | `devflow run ...` | command that runs one group and writes the `DEVFLOW_RESULT` file |
| `verify-command` | none | command that checks the results after the gate passed. The gate job fails if it does |
| `db-image` | none | PostgreSQL image of the run jobs. Empty starts no database |
| `env` | none | lines of `NAME=value`. They appear in logs, so give no secrets |
| `scope` | `all` | `changed` tests only what a pull request changes (`devflow plan --scope changed`) and builds every package, except for a check of `scope: tests`. Runs that are not for a pull request always use `all`. Any other value fails the run |
| `all` | `false` | ignore pass records |
| `go-version-file` | `go.mod` | file that names the Go version. Set it if there is no `go.mod` at the root |
| `runs-on` | `ubuntu-latest` | runner label |
| `timeout-minutes` | `30` | timeout of each job |

`test-command`, `prepare` and `db-image` are hashed with the targets and written into the plan, so give no secrets in them.

Commands run at the repository root with `bash -eo pipefail`, with `devflow` on `PATH`.

| Command | Environment variables |
|---|---|
| `test-command` | `DEVFLOW_PLAN` (plan file), `DEVFLOW_GROUP` (group name), `DEVFLOW_RESULT` (result file) |
| `verify-command` | `DEVFLOW_PLAN`, `DEVFLOW_RESULTS` (directory of the result files) |

`env` applies to preparing, planning, testing, building, compiling and verifying. The gate job does not run `prepare`.

## Jobs

| Job | Runs | Does |
|---|---|---|
| `plan` | always | restores the pass records and runs `devflow plan`. A pull request reads `.devflow.yaml` of its base commit |
| `run` | if there are groups | runs `test-command` per group and uploads the results. A failed group does not stop the others |
| `build` | if the plan has a build | runs `devflow build` and uploads its result |
| `gate` | always | runs `devflow gate` and writes its output to the job summary. It also fails without a plan, or if an earlier job failed or was cancelled |
| `record` | default branch, not for pull requests, plan passed | runs `devflow record`, also after failed tests, and saves the pass records |
| `build cache` | default branch, not for pull requests, plan passed | compiles every package of the check with the `args` of the plan and saves the build cache. No test runs |

With `scope: changed`, the base is the first parent of the merge commit of the pull request, `HEAD^1`. The workflow fetches it when the checkout is too shallow, so the default `fetch-depth` works. It fails if `HEAD` is not a merge commit or the base cannot be fetched.

`verify-command` also finds the build result, `build.json`, below `DEVFLOW_RESULTS`.

A pull request's change to `.devflow.yaml` applies after the merge. If the base has no file, the file of the pull request is read; if the base file lacks the check, planning fails.

The database has the user `postgres`, no password (`POSTGRES_HOST_AUTH_METHOD=trust`) and listens on `localhost:5432`.

The check to require is `<name of the calling job> / gate`.

## Pass records and caches

| Cache | Key | Saved by | Restored by |
|---|---|---|---|
| pass records | `devflow-records:<check>:<run id>-<attempt>` | `record` | `plan` and `record`, the most recent |
| build and modules | `devflow-go:<os>-<arch>:<check>:<sha>` | `build cache` | every job, the most recent |

- The cache of `setup-go` is off.
- `record` jobs of a check run one at a time. Up to 100 wait; GitHub cancels those beyond, and does not guarantee their order.

## Fork pull requests

- Called on `pull_request`, the workflow runs without secrets.
- `record` and `build cache` do not run. GitHub scopes caches of a pull request run to that pull request, so the caches of the default branch do not change.
- Do not call it on `pull_request_target`: it checks out the base, not the code of the pull request.

## Example

`.github/workflows/example.yml` calls `go.yml` with `scope: changed` and the check `example` of the root `.devflow.yaml` (`testdata/example`). It runs on pull requests and `main` pushes that change the workflows, the configuration, devflow or the example.

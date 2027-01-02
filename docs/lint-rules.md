# Shared lint rules

`devflow lint-config` compares the `.golangci.yml` (version 2) of a repository and the golangci-lint version it requires with the rules below. It reads the YAML and one `go.mod` only: it does not run golangci-lint, and golangci-lint is not a dependency.

```sh
devflow lint-config [--config <file>] [--go-mod <file>]
```

- `--config`: the configuration to compare, relative to the working directory. Default `.golangci.yml` at the repository root. A module in a subdirectory names its own file.
- `--go-mod`: the file that requires golangci-lint, relative to the working directory. Default the nearest `go.mod` from the working directory up to the repository root. A repository that keeps golangci-lint in a module of its own, such as `tools/golangci-lint/go.mod`, names that file.
- Exceptions are read from the working tree `.devflow.yaml` at the repository root ("Exceptions" below).
- Each rule that is not followed is one line, `<rule>: <what differs and what it should be>`, followed by the applied exceptions, which are printed on a pass too. The order is that of the table.
- Exit code 0 passes, 1 fails, 2 is a usage, configuration or input error, such as a `go.mod` that is not found, read or parsed.

## Rules

A linter is on if `linters.enable` lists it, or if `linters.default` includes it (`standard` without the key, or `all`), and `linters.disable` does not list it. With `fast`, only `linters.enable` counts. `linters.fast-only: true` turns off the slow linters, even enabled ones: every linter of the rules but `depguard`, `gochecknoinits`, `ineffassign` and `nolintlint`. The formatters stay on.

| Rule | Checked | Chosen by the repository |
|---|---|---|
| `gofmt`, `goimports` | listed in `formatters.enable` | formatter settings |
| `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused` | the linter is on | linter settings |
| `bodyclose`, `rowserrcheck`, `gochecknoinits` | the linter is on | linter settings |
| `nolintlint` | on, with `require-specific` and `require-explanation` true and `allow-no-explanation` empty | `allow-unused` |
| `exhaustive` | on, `check` has `switch` and `mapliteral`, and no setting narrows what is checked: `default-signifies-exhaustive`, `explicit-exhaustive` (and `-switch`, `-map`), `only-types`, `package-scope-only`, `only-iota-constants`, `disregard-constants-bitwise` | `ignore-types`, `ignore-constants` |
| `argument-limit` | `revive` is on, and its `argument-limit` rule is listed, not disabled, with a limit of 4 or less | a lower limit, other revive rules |
| `uuid-v4` | `forbidigo` is on with `analyze-types: true` and reports `uuid.New`, `NewRandom`, `NewString` and `NewRandomFromReader` of `github.com/google/uuid` | patterns and messages |
| `error-boundaries` | the same for `errors.Is`, `As` and `AsType` of `errors` | patterns, messages, paths where they are allowed |
| `layer-imports` | `depguard` is on with at least one rule | the rules |
| `embed-imports` | `depguard` is on and a rule denies `pkg: embed` | the paths |
| `globalstate`, `deferrelease`, `resultcount`, `packagevar`, `blankimport`, `goroutine`, `anyuse` | the `devflow` plugin is on, and the name is not in its `settings.disable` | settings of each analyzer |
| `concretetype` | the same, and `settings.concretetype.types` is not empty | the packages |
| `siblingimport` | the same, and `settings.siblingimport.groups` is not empty | the groups |
| `golangci-version` | the `go.mod` requires `github.com/golangci/golangci-lint/v2` at `v2.16.0`, also as `// indirect` | nothing |

- The `forbid` entries are matched as `forbidigo` matches them: `pattern` against `uuid.New` and the like, `pkg` against the import path. An entry without `pkg` matches every package.
- The `devflow` plugin ([`lint/README.md`](../lint/README.md)) is on if `linters.settings.custom.devflow` has `type: module` and the linter `devflow` is on. A module plugin belongs to the `standard` linters.

### Exclusions

An entry of `linters.exclusions.rules` without `path`, `path-except` and `source` covers every file, so it turns rules of its linters off:

- `devflow`: a `text` that starts with `<name>:` turns off the rule of that name only.
- `revive`: `text` is matched against the `argument-limit` message, `argument-limit: maximum number of arguments per function exceeded; max 4 but got 5`, with up to 32 arguments over the limit.
- `forbidigo`: `text` is matched against the message of each forbidden function, and only the matching reports are off.
- Any other `text`, or none, turns off every rule of the linter.

## Example

This file follows every rule. Replace the module path and the directories.

```yaml
version: "2"
linters:
  default: standard
  enable:
    - bodyclose
    - depguard
    - devflow
    - exhaustive
    - forbidigo
    - gochecknoinits
    - nolintlint
    - revive
    - rowserrcheck
  settings:
    nolintlint:
      require-specific: true
      require-explanation: true
    exhaustive:
      check: [switch, mapliteral]
    revive:
      rules:
        - name: argument-limit
          arguments: [4]
    forbidigo:
      analyze-types: true
      forbid:
        - pattern: ^uuid\.(New|NewRandom|NewString|NewRandomFromReader)$
          pkg: ^github\.com/google/uuid$
          msg: use uuid.NewV7
        - pattern: ^errors\.(Is|As|AsType)$
          pkg: ^errors$
          msg: compare errors at a boundary only
    depguard:
      rules:
        layers:
          files: ["**/internal/domain/**"]
          deny:
            - pkg: example.com/app/internal/server
              desc: the domain does not depend on the server
        embed:
          files: ["!**/internal/assets/**"]
          deny:
            - pkg: embed
              desc: embed files in internal/assets
    custom:
      devflow:
        type: module
        settings:
          concretetype:
            types: [internal/store/...]
          siblingimport:
            groups:
              - dir: internal/domain # each directory below it is one feature
                shared: [entity, errcode] # subdirectories anyone may import; optional
            test_suffixes: [test, storetest] # <feature><suffix> is a test package; optional
  exclusions:
    rules:
      # Only the boundary may compare errors.
      - path: internal/server/
        linters: [forbidigo]
        text: errors\.
formatters:
  enable:
    - gofmt
    - goimports
```

## Exceptions

A repository that does not follow a rule names it in `.devflow.yaml` with the reason:

```yaml
version: 1
lint:
  exceptions:
    rowserrcheck: the repository has no SQL rows
```

- The key is a rule name of the table; an unknown name is an error (exit 2). The reason is a non-empty string.
- An exception for a rule that the configuration follows fails, so that it is removed.
- `golangci-version` covers both another version and a `go.mod` without golangci-lint.
- A `.devflow.yaml` with `version` and `lint` alone is enough. Without the file there are no exceptions.

## Not compared

- Exclusions with `path`, `path-except` or `source`, `linters.exclusions.presets`, `paths` and `paths-except`, `formatters.exclusions`, `issues`, `severity`, `run` and `//nolint` comments.
- `ignore-types` and `ignore-constants` of `exhaustive`, and the settings of other linters that the table does not name.
- The content of `depguard` rules, except the `embed` entry, and the paths of any rule.
- The settings of the `devflow` analyzers, except `disable`, `concretetype.types` and `siblingimport.groups`. `concretetype.remaining` is not compared.
- Linters, custom plugins and settings that the repository adds. Unknown keys are ignored.
- `replace` directives of the `go.mod`: the version of `require` counts.

## CI

Add `devflow` to the module, then run it from the module:

```sh
go get -tool github.com/lablup/devflow/cmd/devflow@main
go tool devflow lint-config
```

If golangci-lint is required by another module, add `--go-mod <file>`.

A module that already requires `github.com/lablup/devflow`, such as one that builds the lint plugin, can also run:

```sh
go run github.com/lablup/devflow/cmd/devflow lint-config
```

`go run` exits with 1 for every failure of the command.

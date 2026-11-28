# lieuwe

lieuwe assumes AWS IAM Identity Center (SSO) roles in your current shell. Pick a profile and
your shell gets temporary role credentials. You can also open the AWS console as that role, or
run one command with its credentials.

- Works with **any** AWS IAM Identity Center organisation. Nothing in lieuwe is tied to one
  company, start URL or account.
- **macOS only.** Role credentials are cached in the macOS Keychain.
- Shares the SSO login with the AWS CLI v2 (`~/.aws/sso/cache`), so one `lieuwe login` works for
  both tools.
- Reads and writes the standard `~/.aws/config`. `lieuwe sync` can generate a profile for every
  account and role you have access to.

```sh
lieuwe                                   # pick a profile from a searchable list
lieuwe example-dev/ReadOnly-111111111111 # assume it in this shell
aws sts get-caller-identity
lieuwe -u                                # drop the credentials again
```

## Contents

- [Install](#install)
- [Shell setup](#shell-setup)
- [First run](#first-run)
- [Command reference](#command-reference)
- [Using lieuwe as credential_process](#using-lieuwe-as-credential_process)
- [Environment variables](#environment-variables)
- [Files and security notes](#files-and-security-notes)
- [Troubleshooting](#troubleshooting)
- [Development](#development)

## Install

```sh
brew install sjoerdsantema/tap/lieuwe
```

The Homebrew cask removes the macOS quarantine flag, so Gatekeeper does not block the binary.
Check it with `lieuwe version`.

To upgrade:

```sh
brew update && brew upgrade sjoerdsantema/tap/lieuwe
```

To uninstall:

```sh
brew uninstall sjoerdsantema/tap/lieuwe
```

Also remove the `lieuwe init` line from your shell startup file. If you want to delete
lieuwe's own files, run `lieuwe logout --all` first, then `rm -rf ~/.lieuwe` (see
[Files and security notes](#files-and-security-notes)).

## Shell setup

A program cannot change the environment of the shell that started it. `lieuwe init` therefore
prints a small shell function named `lieuwe`. The function runs the real binary and evals the
`export`/`unset` statements it prints. You need it for `lieuwe <profile>` and `lieuwe -u`. All
other commands (`exec`, `console`, `creds`, `login`, …) also work without it.

**zsh**: add this line to `~/.zshrc`:

```sh
eval "$(command lieuwe init zsh)"
```

**bash**: add this line to `~/.bash_profile`:

```sh
eval "$(command lieuwe init bash)"
```

Then restart your shell (open a new terminal tab, or run `exec $SHELL -l`).

The same line also sets up tab-completion of profile names and aliases:

- **zsh**: `compinit` must run *before* the `lieuwe init` line. Frameworks such as oh-my-zsh do
  this for you. Otherwise put `autoload -Uz compinit && compinit` above it.
- **bash**: completion needs bash-completion (`brew install bash-completion@2`), loaded before
  the `lieuwe init` line. Without it, lieuwe still works but TAB does not complete.

Optional: show the active profile in your prompt (zsh):

```sh
setopt PROMPT_SUBST; RPROMPT='$(lieuwe status --prompt)'
```

## First run

### 1. Describe your SSO portal in `~/.aws/config`

lieuwe needs an `sso-session` that points at your organisation's AWS access portal. Your AWS
administrator can tell you the start URL and region. Example:

```ini
[sso-session example]
sso_start_url = https://example.awsapps.com/start/
sso_region = eu-central-1
sso_registration_scopes = sso:account:access
```

lieuwe also understands older profiles that have `sso_start_url` inline instead of an
`sso_session` reference. `lieuwe doctor` points out these profiles.

### 2. Log in

```sh
lieuwe login
```

lieuwe opens the device authorization page in your browser, where you approve the login.
The SSO token is written to `~/.aws/sso/cache`, the same cache the AWS CLI uses.

### 3. Generate profiles

```sh
lieuwe sync --dry-run   # show what would be added
lieuwe sync
```

`sync` writes one profile per account and role, for example:

```ini
# BEGIN lieuwe managed profiles
[profile example-dev/ReadOnly-111111111111]
sso_session = example
sso_account_id = 111111111111
sso_role_name = ReadOnly
region = eu-central-1
# END lieuwe managed profiles
```

You can also write profiles by hand. Any profile with `sso_account_id` and `sso_role_name` works.

### 4. Assume a role

```sh
lieuwe                                     # searchable list (recently used profiles first)
lieuwe example-dev/ReadOnly-111111111111   # assume a profile directly
lieuwe example-dev                         # inexact name: the list opens, filtered on it
lieuwe status                              # what is active, and for how long
lieuwe -u                                  # remove the credentials from this shell
```

Long profile names are tedious to type, so give them an alias:

```sh
lieuwe alias set dev example-dev/ReadOnly-111111111111
lieuwe dev
```

## Command reference

`lieuwe --help` and `lieuwe <command> --help` show the full help. Anywhere a profile is
accepted, you can also give an alias (see [`lieuwe alias`](#lieuwe-alias)). When the profile is
missing or the name is inexact, lieuwe opens the interactive list if a terminal is available.

### `lieuwe [profile]` (assume a role)

Without a command, lieuwe assumes a profile into the current shell. This needs the
[shell wrapper](#shell-setup). It exports `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`,
`AWS_SESSION_TOKEN`, `AWS_PROFILE`, `AWS_REGION`, `AWS_DEFAULT_REGION`,
`AWS_CREDENTIAL_EXPIRATION` and `LIEUWE_ACTIVE_PROFILE`. When the SSO session has expired and
you are in a terminal, lieuwe starts `lieuwe login` for you.

| Flag | Meaning |
| --- | --- |
| `-u`, `--unset` | remove lieuwe's AWS variables from the current shell |
| `-r`, `--region REGION` | region to export (default: the profile's region, else the `default_region` setting, else the SSO region) |
| `--profile-only` | export only `AWS_PROFILE` and the region. SDKs then refresh credentials from the SSO token themselves |
| `-c`, `--console` | open the AWS console for the profile instead of exporting credentials (works without the wrapper) |
| `--browser NAME`, `--isolate` | with `-c`: browser choice, see [`lieuwe console`](#lieuwe-console) |
| `-v`, `--version` | print the version |

```sh
lieuwe example-dev/ReadOnly-111111111111 -r us-east-1
lieuwe example-prod/ReadOnly-222222222222 -c
lieuwe -u
```

After a pass-through command, the wrapper warns when the active credentials have less than
5 minutes left.

### `lieuwe alias`

Manage short aliases for long profile names. Aliases live in the `[aliases]` section of
`~/.lieuwe/config` and work wherever a profile is accepted. `AWS_PROFILE` is always set to the
real profile name, and a real profile name takes precedence over an alias.

- `lieuwe alias set <alias> <profile>`: create or change an alias
- `lieuwe alias list` (`ls`) `[--json]`: list aliases
- `lieuwe alias rm <alias>` (`remove`, `unset`): remove an alias

```sh
lieuwe alias set prod example-prod/ReadOnly-222222222222
lieuwe exec prod -- aws s3 ls
```

### `lieuwe completion`

Generates a cobra completion script for `bash`, `zsh`, `fish` or `powershell`. You normally do
not need it: `lieuwe init zsh|bash` already loads completion for zsh and bash.

```sh
lieuwe completion fish > ~/.config/fish/completions/lieuwe.fish
```

### `lieuwe config`

Show or change lieuwe's settings in `~/.lieuwe/config` (`$LIEUWE_HOME/config` when
`LIEUWE_HOME` is set).

| Setting | Meaning |
| --- | --- |
| `default_region` | region used when neither `--region` nor the profile sets one |
| `default_sso_session` | sso-session used by `login`, `logout` and `sync` when `--session` is not given |
| `browser` | browser for the console: `default`, `chrome`, `brave`, `edge`, `arc`, `firefox`, `safari` |
| `browser_isolation` | `true` to open each profile in its own browser session (default `false`) |

- `lieuwe config get <key>`: print a value (exit 1 when unset)
- `lieuwe config set <key> <value>`: validate and store a value
- `lieuwe config unset <key>`: remove a value
- `lieuwe config list [--json]`: print the settings that are set
- `lieuwe config path`: print the location of the settings file

```sh
lieuwe config set default_region eu-west-1
lieuwe config set browser chrome
```

### `lieuwe console`

Open the AWS web console in the browser, signed in as the profile's role, through the AWS
federation sign-in endpoint. Works without the shell wrapper. `lieuwe <profile> -c` does the
same thing.

| Flag | Meaning |
| --- | --- |
| `--service NAME` | console service to open, e.g. `s3`, `ec2`, `cloudwatch` (default: console home) |
| `-r`, `--region REGION` | console region |
| `--browser NAME` | `default`, `chrome`, `brave`, `edge`, `arc`, `firefox`, `safari` (default: the `browser` setting, else the system default) |
| `--isolate` | separate browser profile per lieuwe profile (chrome, brave, edge), so consoles of different accounts can be signed in side by side |
| `--url` | print the sign-in URL to stdout instead of opening it. **The URL contains a sign-in token, so treat it as a secret** |

```sh
lieuwe console example-dev/ReadOnly-111111111111
lieuwe console dev --service s3 --region eu-west-1
lieuwe console dev --browser chrome --isolate
```

### `lieuwe creds`

Print temporary role credentials as `credential_process` JSON (Version 1) on stdout. Credentials
are cached in the macOS Keychain (service `lieuwe`) and reused while at least 5 minutes remain.
`--refresh` ignores the cache. See
[Using lieuwe as credential_process](#using-lieuwe-as-credential_process).

```sh
lieuwe creds example-dev/ReadOnly-111111111111
```

### `lieuwe doctor`

Check the installation and print what to fix: the binary on `PATH`, the AWS config and its SSO
profiles and sessions, the shell wrapper line in your rc file, cached SSO tokens, permissions of
the files under `~/.lieuwe`, and whether the (optional) AWS CLI is installed. It reads only
local files: it makes no network calls, starts no login and never prints token contents. Exits
1 when a check fails (warnings do not fail). `--json` prints `{"checks":[...],"ok":bool}` on
stdout.

```sh
lieuwe doctor
```

### `lieuwe exec`

Run one command with a profile's role credentials, without changing the current shell. Works
without the shell wrapper. The command gets the same variables as `lieuwe <profile>`, and AWS
credential variables already in the environment are replaced. lieuwe replaces itself with the
command, so exit codes, signals and stdin/stdout/stderr pass through. `-r`/`--region` sets the
region.

```sh
lieuwe exec example-dev/ReadOnly-111111111111 -- aws sts get-caller-identity
lieuwe exec dev -r us-east-1 -- ./deploy.sh
```

### `lieuwe help`

Show help for lieuwe or for a command: `lieuwe help sync` is the same as `lieuwe sync --help`.

### `lieuwe init`

Print the shell function described in [Shell setup](#shell-setup), for `zsh` or `bash`.

```sh
eval "$(command lieuwe init zsh)"
```

### `lieuwe login`

Sign in to the SSO portal with the device authorization flow and cache the token in
`~/.aws/sso/cache`, shared with the AWS CLI. Without flags, lieuwe uses the
`default_sso_session` setting, else the only sso-session in the config (or the only legacy
start URL).

| Flag | Meaning |
| --- | --- |
| `--session NAME` | the `[sso-session NAME]` to log in to |
| `--profile NAME` | log in to the SSO portal of this profile |
| `--no-browser` | print the verification URL to stderr instead of opening a browser |

```sh
lieuwe login --session example
```

### `lieuwe logout`

Revoke the SSO session at the portal, delete its token from `~/.aws/sso/cache`, and delete the
role credentials cached for every profile of that session. Other AWS CLI sessions in the cache
are left alone. Shells that already assumed a role keep their variables until you run
`lieuwe -u` in them.

| Flag | Meaning |
| --- | --- |
| `--session NAME` / `--profile NAME` | which session to log out of |
| `--all` | every SSO session in the config, plus all cached role credentials |
| `--no-revoke` | do not contact the portal (local cleanup only) |

```sh
lieuwe logout --all
```

### `lieuwe profiles`

List the SSO profiles in the AWS config as a NAME/ACCOUNT/ROLE/REGION table.

- `--json`: print a JSON array
- `--recent`: only recently used profiles, most recent first

```sh
lieuwe profiles --recent
```

### `lieuwe status`

Alias: `lieuwe whoami`. Show the profile active in this shell, its account, role and region,
and how long the credentials remain valid. It reads only the environment and the AWS config,
and makes no network calls. Exits 1 when no profile is active.

- `--json`: print the status as JSON
- `--prompt`: print a compact segment such as `example-dev/ReadOnly-111111111111|37m` (or
  nothing when inactive) for your shell prompt. Exit status is 0 in this mode

```sh
lieuwe whoami
```

### `lieuwe sync`

Discover every account and role you can access through an sso-session, and write a profile for
each into the AWS config. Profiles are named `<accountName>/<roleName>-<accountId>` and are
written between `# BEGIN lieuwe managed profiles` and `# END lieuwe managed profiles`. Only that
block is rewritten. A role that a hand-written profile already covers is skipped and reported.
Before writing, lieuwe backs up the config to `<config>.lieuwe-backup-<timestamp>`. You need a
valid SSO token, so run `lieuwe login` first.

| Flag | Meaning |
| --- | --- |
| `--dry-run` | print what would change to stderr, write nothing |
| `--session NAME` | sso-session to sync (default: `default_sso_session`, else the only one) |
| `-r`, `--region REGION` | region for generated profiles (default: `default_region`, else the session's `sso_region`) |
| `--prune` | remove managed profiles that SSO no longer returns |
| `--adopt` | move covered hand-written profiles into the managed block under the generated name |

```sh
lieuwe sync --dry-run --prune
```

### `lieuwe version`

Print the version, commit and build date (also `lieuwe --version`).

## Using lieuwe as credential_process

Tools that read `~/.aws/config` themselves (the AWS CLI, SDKs, Terraform, …) can get role
credentials from lieuwe without the shell wrapper. Add a profile that calls `lieuwe creds`:

```ini
[profile example-dev-cp]
credential_process = lieuwe creds example-dev/ReadOnly-111111111111
region = eu-central-1
```

```sh
AWS_PROFILE=example-dev-cp aws sts get-caller-identity
```

If Homebrew's `bin` directory is not on the `PATH` that the tool uses, give the full path
(`/opt/homebrew/bin/lieuwe` on Apple silicon, `/usr/local/bin/lieuwe` on Intel). When the SSO
session has expired and a terminal is attached, `lieuwe creds` starts a login. Otherwise it
fails with a hint to run `lieuwe login`.

## Environment variables

Read by lieuwe:

| Variable | Default | Meaning |
| --- | --- | --- |
| `AWS_CONFIG_FILE` | `~/.aws/config` | AWS config file to read (and, for `sync`, write) |
| `LIEUWE_HOME` | `~/.lieuwe` | lieuwe's own directory (settings, state, file credential cache, browser profiles) |
| `LIEUWE_SSO_CACHE_DIR` | `~/.aws/sso/cache` | SSO token cache directory |
| `LIEUWE_CREDS_BACKEND` | Keychain | set to `file` to cache role credentials in `$LIEUWE_HOME/cache/creds` instead of the Keychain |

Exported by `lieuwe <profile>` (and set for the child by `lieuwe exec`):

| Variable | Value |
| --- | --- |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` | the temporary role credentials |
| `AWS_CREDENTIAL_EXPIRATION` | expiry time (RFC 3339) |
| `AWS_PROFILE` | the real profile name (never the alias) |
| `AWS_REGION`, `AWS_DEFAULT_REGION` | the resolved region |
| `LIEUWE_ACTIVE_PROFILE` | the profile lieuwe assumed, used by `lieuwe status` |

With `--profile-only`, only `AWS_PROFILE`, `LIEUWE_ACTIVE_PROFILE` and the region variables are
set. `lieuwe -u` unsets all of them. `LIEUWE_SHELL` is set internally by the shell wrapper, so
do not set it yourself.

## Files and security notes

| Path | Contents |
| --- | --- |
| `~/.aws/config` | your profiles. `lieuwe sync` only rewrites its managed block and backs up the file first |
| `~/.aws/sso/cache/` | SSO tokens, shared with the AWS CLI v2. lieuwe keeps its own client registration there too |
| macOS Keychain, service `lieuwe` | cached role credentials, one item per profile |
| `~/.lieuwe/config` | settings and aliases |
| `~/.lieuwe/state.json` | recently used profiles |
| `~/.lieuwe/cache/creds/` | role credentials, only with `LIEUWE_CREDS_BACKEND=file` |
| `~/.lieuwe/browser-profiles/` | per-profile browser data for `console --isolate` |

- lieuwe creates its cache and state files with mode `0600` in directories with mode `0700`,
  and writes them atomically. `lieuwe doctor` warns when permissions are looser and prints the
  `chmod` fix.
- lieuwe never logs secrets or token contents. Error messages are scrubbed of credentials and
  sign-in URLs. When lieuwe stores credentials in the Keychain, it passes the secret on stdin
  to `/usr/bin/security`, not as a command-line argument.
- The only output that contains secrets is output you ask for: `lieuwe creds`, `console --url`
  (a sign-in token), and the `export` lines that the shell wrapper evals.
- `lieuwe logout` removes the SSO token and cached role credentials. Shells that already
  assumed a role keep their variables until `lieuwe -u` or until the credentials expire.

## Troubleshooting

**Start with `lieuwe doctor`.** It checks the binary, the AWS config, the shell wrapper line,
SSO tokens and file permissions, and prints a `fix:` line for each problem.

- **`lieuwe <profile>` prints `export …` lines, or does not change the shell.** The shell
  wrapper is not loaded. Add the [`lieuwe init`](#shell-setup) line to your rc file and restart
  the shell. `type lieuwe` should say it is a shell function.
- **`command not found: compdef`** (zsh). An older setup loaded completion before `compinit`
  had run. Make sure `compinit` runs before the `eval "$(command lieuwe init zsh)"` line, and
  that you use the line exactly as shown (the current init output checks for `compdef` first).
- **No TAB completion in bash.** Install and load bash-completion before the `lieuwe init`
  line.
- **Expired session / "run `lieuwe login`".** The SSO token has expired. Run `lieuwe login`
  (or `lieuwe login --session <name>`). In a terminal, `lieuwe <profile>` starts the login
  for you.
- **Credentials about to expire.** The wrapper warns when fewer than 5 minutes are left. Run
  `lieuwe <profile>` again to refresh, or use `--profile-only` so SDKs refresh from the SSO
  token themselves.
- **`unknown profile`.** Check `lieuwe profiles` and `lieuwe alias list`. Run `lieuwe sync`
  when new accounts or roles have been assigned to you.
- **`sync` needs a session.** With more than one sso-session, pass `--session` or set
  `lieuwe config set default_sso_session <name>`.

## Development

You need Go (see `go.mod`) and macOS.

```sh
make build       # bin/lieuwe, version from git describe
make fmt-check   # gofmt check
make vet         # go vet ./...
make snapshot    # local GoReleaser build into dist/, publishes nothing
make install     # install the binary
```

When you try commands during development, point lieuwe away from your real files:

```sh
export AWS_CONFIG_FILE=$PWD/testdata/aws_config
export LIEUWE_HOME=$PWD/.scratch/home
export LIEUWE_SSO_CACHE_DIR=$PWD/.scratch/sso-cache
export LIEUWE_CREDS_BACKEND=file
```

The release process for maintainers (tags, GoReleaser, the Homebrew tap) is in
[RELEASING.md](RELEASING.md).

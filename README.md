# hodor

hodor assumes AWS IAM Identity Center (SSO) roles in your current shell. Pick a profile and
your shell gets temporary role credentials. You can also open the AWS console as that role, or
run one command with its credentials.

- Works with **any** AWS IAM Identity Center organisation. Nothing in hodor is tied to one
  company, start URL or account.
- **macOS only.** Role credentials are cached in the macOS Keychain.
- Shares the SSO login with the AWS CLI v2 (`~/.aws/sso/cache`), so one `hodor login` works for
  both tools.
- Reads and writes the standard `~/.aws/config`. `hodor sync` can generate a profile for every
  account and role you have access to.

```sh
hodor                                   # pick a profile from a searchable list
hodor example-dev/ReadOnly-111111111111 # assume it in this shell
aws sts get-caller-identity
hodor -u                                # drop the credentials again
```

## Contents

- [Install](#install)
- [Shell setup](#shell-setup)
- [First run](#first-run)
- [Command reference](#command-reference)
- [Using hodor as credential_process](#using-hodor-as-credential_process)
- [Colours and theme](#colours-and-theme)
- [Environment variables](#environment-variables)
- [Files and security notes](#files-and-security-notes)
- [Troubleshooting](#troubleshooting)
- [Development](#development)

## Install

```sh
brew install sjoerdsantema/tap/hodor
```

The Homebrew cask removes the macOS quarantine flag, so Gatekeeper does not block the binary.
Check it with `hodor version`.

To upgrade:

```sh
brew update && brew upgrade sjoerdsantema/tap/hodor
```

To uninstall:

```sh
brew uninstall sjoerdsantema/tap/hodor
```

Also remove the `hodor init` line from your shell startup file. If you want to delete
hodor's own files, run `hodor logout --all` first, then `rm -rf ~/.hodor` (see
[Files and security notes](#files-and-security-notes)).

## Shell setup

A program cannot change the environment of the shell that started it. `hodor init` therefore
prints a small shell function named `hodor`. The function runs the real binary and evals the
`export`/`unset` statements it prints. You need it for `hodor <profile>` and `hodor -u`. All
other commands (`exec`, `console`, `creds`, `login`, …) also work without it.

The easiest way: just run `hodor` in a terminal. The first time, it offers to add the line
below to your shell startup file (`[Y/n]`). Then open a new terminal.

To add it yourself instead:

**zsh**: add this line to `~/.zshrc`:

```sh
eval "$(command hodor init zsh)"
```

**bash**: add this line to `~/.bash_profile`:

```sh
eval "$(command hodor init bash)"
```

Then restart your shell (open a new terminal tab, or run `exec $SHELL -l`).

The same line also sets up tab-completion of profile names and aliases:

- **zsh**: `compinit` must run *before* the `hodor init` line. Frameworks such as oh-my-zsh do
  this for you. Otherwise put `autoload -Uz compinit && compinit` above it.
- **bash**: completion needs bash-completion (`brew install bash-completion@2`), loaded before
  the `hodor init` line. Without it, hodor still works but TAB does not complete.

Optional: show the active profile in your prompt (zsh):

```sh
setopt PROMPT_SUBST; RPROMPT='$(hodor status --prompt)'
```

## First run

### 1. Describe your SSO portal in `~/.aws/config`

hodor needs an `sso-session` that points at your organisation's AWS access portal. Your AWS
administrator can tell you the start URL and region.

The easiest way is `hodor setup` (hodor also offers it when you run `hodor`, `hodor login` or
`hodor sync` and the AWS config has no SSO setup yet). It asks for the start URL, SSO region,
a session name and the default region for your profiles, adds the `sso-session` (after a
backup), then logs you in and generates your profiles, which covers steps 2 and 3 below.

To write it by hand instead:

```ini
[sso-session example]
sso_start_url = https://example.awsapps.com/start/
sso_region = eu-central-1
sso_registration_scopes = sso:account:access
```

hodor also understands older profiles that have `sso_start_url` inline instead of an
`sso_session` reference. `hodor doctor` points out these profiles.

### 2. Log in

```sh
hodor login
```

hodor opens the device authorization page in your browser, where you approve the login.
The SSO token is written to `~/.aws/sso/cache`, the same cache the AWS CLI uses.

### 3. Generate profiles

```sh
hodor sync --dry-run   # show what would be added
hodor sync
```

`sync` writes one profile per account and role, for example:

```ini
# BEGIN hodor managed profiles
[profile example-dev/ReadOnly-111111111111]
sso_session = example
sso_account_id = 111111111111
sso_role_name = ReadOnly
region = eu-central-1
# END hodor managed profiles
```

You can also write profiles by hand. Any profile with `sso_account_id` and `sso_role_name` works.

### 4. Assume a role

```sh
hodor                                     # searchable list (recently used profiles first)
hodor example-dev/ReadOnly-111111111111   # assume a profile directly
hodor example-dev                         # inexact name: the list opens, filtered on it
hodor status                              # what is active, and for how long
hodor -u                                  # remove the credentials from this shell
```

Long profile names are tedious to type, so give them an alias:

```sh
hodor alias set dev example-dev/ReadOnly-111111111111
hodor dev
```

## Command reference

`hodor --help` and `hodor <command> --help` show the full help. Anywhere a profile is
accepted, you can also give an alias (see [`hodor alias`](#hodor-alias)). When the profile is
missing or the name is inexact, hodor opens the interactive list if a terminal is available.

### `hodor [profile]` (assume a role)

Without a command, hodor assumes a profile into the current shell. This needs the
[shell wrapper](#shell-setup). It exports `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`,
`AWS_SESSION_TOKEN`, `AWS_PROFILE`, `AWS_REGION`, `AWS_DEFAULT_REGION`,
`AWS_CREDENTIAL_EXPIRATION` and `HODOR_ACTIVE_PROFILE`. When the SSO session has expired and
you are in a terminal, hodor starts `hodor login` for you.

| Flag | Meaning |
| --- | --- |
| `-u`, `--unset` | remove hodor's AWS variables from the current shell |
| `-r`, `--region REGION` | region to export (default: the profile's region, else the `default_region` setting, else the SSO region) |
| `--profile-only` | export only `AWS_PROFILE` and the region. SDKs then refresh credentials from the SSO token themselves |
| `-c`, `--console` | open the AWS console for the profile instead of exporting credentials (works without the wrapper) |
| `--browser NAME`, `--isolate`, `--fresh` | with `-c`: browser choice, see [`hodor console`](#hodor-console) |
| `-v`, `--version` | print the version |

```sh
hodor example-dev/ReadOnly-111111111111 -r us-east-1
hodor example-prod/ReadOnly-222222222222 -c
hodor -u
```

After a pass-through command, the wrapper warns when the active credentials have less than
5 minutes left.

### `hodor alias`

Manage short aliases for long profile names. Aliases live in the `[aliases]` section of
`~/.hodor/config` and work wherever a profile is accepted. `AWS_PROFILE` is always set to the
real profile name, and a real profile name takes precedence over an alias.

- `hodor alias set <alias> <profile>`: create or change an alias
- `hodor alias list` (`ls`) `[--json]`: list aliases
- `hodor alias rm <alias>` (`remove`, `unset`): remove an alias

```sh
hodor alias set prod example-prod/ReadOnly-222222222222
hodor exec prod -- aws s3 ls
```

### `hodor completion`

Generates a cobra completion script for `bash`, `zsh`, `fish` or `powershell`. You normally do
not need it: `hodor init zsh|bash` already loads completion for zsh and bash.

```sh
hodor completion fish > ~/.config/fish/completions/hodor.fish
```

### `hodor config`

Show or change hodor's settings in `~/.hodor/config` (`$HODOR_HOME/config` when
`HODOR_HOME` is set).

| Setting | Meaning |
| --- | --- |
| `default_region` | region used when neither `--region` nor the profile sets one |
| `default_sso_session` | sso-session used by `login`, `logout` and `sync` when `--session` is not given |
| `browser` | browser for the console: `default`, `chrome`, `brave`, `edge`, `arc`, `firefox`, `safari` |
| `browser_isolation` | `true` to open each profile in its own browser session (default `false`) |
| `color` | colour output: `auto` (default, only on a terminal), `always` or `never`; see [Colours and theme](#colours-and-theme) |

- `hodor config get <key>`: print a value (exit 1 when unset)
- `hodor config set <key> <value>`: validate and store a value
- `hodor config unset <key>`: remove a value
- `hodor config list [--json]`: print the settings that are set
- `hodor config path`: print the location of the settings file

```sh
hodor config set default_region eu-west-1
hodor config set browser chrome
hodor config set color never
```

### `hodor console`

Open the AWS web console in the browser, signed in as the profile's role, through the AWS
federation sign-in endpoint. Works without the shell wrapper. `hodor <profile> -c` does the
same thing.

`-s`/`--service` takes a shorthand (case-insensitive) or a console path name. Unknown names are
passed through as `<name>/home`, so consoles without a shorthand still work. On the root command
`-s` implies `-c`, so `hodor dev -s vpc` opens the VPC console. TAB completes the shorthands.

| Shorthand | Console | Shorthand | Console |
| --- | --- | --- | --- |
| `ec2` | EC2 | `iam` | IAM (global) |
| `s3` | S3 | `kms` | KMS |
| `ddb`, `dynamodb` | DynamoDB | `secrets` | Secrets Manager |
| `vpc` | VPC | `sso` | IAM Identity Center |
| `tgw` | VPC transit gateways | `gd`, `guardduty` | GuardDuty |
| `sg` | EC2 security groups | `sh`, `securityhub` | Security Hub |
| `elb`, `alb` | EC2 load balancers | `cw`, `cloudwatch` | CloudWatch |
| `asg` | EC2 Auto Scaling groups | `logs` | CloudWatch Logs |
| `lambda` | Lambda | `cfn` | CloudFormation |
| `ecs`, `ecr`, `eks` | containers | `ct`, `cloudtrail` | CloudTrail |
| `rds` | RDS | `ssm` | Systems Manager |
| `r53`, `route53` | Route 53 (global) | `org` | Organizations (global) |
| `cf`, `cloudfront` | CloudFront (global) | `billing`, `ce` | Billing, Cost Explorer (global) |
| `sqs`, `sns`, `sfn`, `events` | messaging, Step Functions, EventBridge | `apigw`, `acm`, `waf` | API Gateway, ACM, WAF |

`hodor console --list-services` prints the full list.

Without isolation, the sign-in signs the browser out of any other AWS console session first,
because AWS refuses a new console sign-in while one is active. To keep several accounts open
side by side, use `--isolate` with chrome, brave or edge: each profile then gets its own browser
profile and hodor skips the sign-out. hodor also remembers until when each isolated console
session is valid (the expiry of the role credentials it signed in with). While it is, opening
the console again goes straight to the console page in that session, without a new sign-in. If
you signed out yourself, or see the AWS sign-in page, add `--fresh` to sign out and in again.

| Flag | Meaning |
| --- | --- |
| `-s`, `--service NAME` | console to open: a shorthand such as `s3`, `ddb`, `kms`, `vpc`, `iam`, `logs`, `cfn`, `ssm`, or any console path name (default: console home) |
| `--list-services` | list all `--service` shorthands and exit |
| `-r`, `--region REGION` | console region |
| `--browser NAME` | `default`, `chrome`, `brave`, `edge`, `arc`, `firefox`, `safari` (default: the `browser` setting, else the system default) |
| `--isolate` | separate browser profile per hodor profile (chrome, brave, edge), so consoles of different accounts can be signed in side by side |
| `--fresh` | with isolation: sign out and in again instead of reusing the profile's console session |
| `--url` | print the sign-in URL to stdout instead of opening it. **The URL contains a sign-in token, so treat it as a secret** |

```sh
hodor console example-dev/ReadOnly-111111111111
hodor console dev -s ddb
hodor console dev --service s3 --region eu-west-1
hodor dev -s kms                       # same as: hodor console dev -s kms
hodor console dev --browser chrome --isolate
```

### `hodor creds`

Print temporary role credentials as `credential_process` JSON (Version 1) on stdout. Credentials
are cached in the macOS Keychain (service `hodor`) and reused while at least 5 minutes remain.
`--refresh` ignores the cache. See
[Using hodor as credential_process](#using-hodor-as-credential_process).

```sh
hodor creds example-dev/ReadOnly-111111111111
```

### `hodor doctor`

Check the installation and print what to fix: the binary on `PATH`, the AWS config and its SSO
profiles and sessions, the shell wrapper line in your rc file, cached SSO tokens, permissions of
the files under `~/.hodor`, EKS entries in your kubeconfig that are not pinned to an existing
profile, and whether the (optional) AWS CLI is installed. It reads only
local files: it makes no network calls, starts no login and never prints token contents. Exits
1 when a check fails (warnings do not fail). `--json` prints `{"checks":[...],"ok":bool}` on
stdout.

```sh
hodor doctor
```

### `hodor exec`

Run one command with a profile's role credentials, without changing the current shell. Works
without the shell wrapper. The command gets the same variables as `hodor <profile>`, and AWS
credential variables already in the environment are replaced. hodor replaces itself with the
command, so exit codes, signals and stdin/stdout/stderr pass through. `-r`/`--region` sets the
region.

```sh
hodor exec example-dev/ReadOnly-111111111111 -- aws sts get-caller-identity
hodor exec dev -r us-east-1 -- ./deploy.sh
```

### `hodor help`

Show help for hodor or for a command: `hodor help sync` is the same as `hodor sync --help`.

### `hodor init`

Print the shell function described in [Shell setup](#shell-setup), for `zsh` or `bash`.

```sh
eval "$(command hodor init zsh)"
```

### `hodor kubeconfig`

Make kubectl use each EKS cluster's own AWS profile, whatever profile is active in the shell, and
with none active.

```sh
hodor kubeconfig add                 # pick a profile, then a cluster
hodor kubeconfig sync --role Admin   # add every cluster your profiles can see
hodor kubeconfig                     # fix entries made by `aws eks update-kubeconfig`
```

**Why:** `aws eks update-kubeconfig --profile X` stores the profile as an `AWS_PROFILE` env var on
the kubectl exec plugin. After `hodor <profile>`, the exported `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`/`AWS_SESSION_TOKEN`
rank above `AWS_PROFILE`, so every cluster gets a token for the assumed role. Clusters in other
accounts then answer `Unauthorized`. hodor writes the profile as an explicit `--profile <name>`
argument instead, which ranks above environment credentials. These entries use the shared SSO
login, so after `hodor login` kubectl works with no hodor profile active.

All three subcommands accept `--kubeconfig FILE` and `--dry-run`. `add` and `sync` write to
`--kubeconfig`, else the first file in `$KUBECONFIG`, else `~/.kube/config`. Every write backs up
the file to `<file>.hodor-backup-<timestamp>` first.

#### `hodor kubeconfig add [profile] [cluster]`

Add one cluster. Without a profile, the profile list is shown. Without a cluster, the clusters in
that account are listed (picked automatically when there is only one). The cluster and user
entries are named after the cluster ARN, like `aws eks update-kubeconfig` names them, so
re-adding a cluster replaces its entry (for example to switch it to another role). Needs
`eks:ListClusters` (without a cluster argument) and `eks:DescribeCluster`.

| Flag | Meaning |
| --- | --- |
| `-r`, `--region REGION` | cluster region (default: the profile's region, else `default_region`, else the SSO region) |
| `--alias NAME` | context name (default: the cluster ARN) |
| `--use` | make it the current context |

```sh
hodor kubeconfig add acme-dev/Admin-111111111111 main --alias acme-dev --use
```

#### `hodor kubeconfig sync`

Scan your accounts and add every EKS cluster that is not in the kubeconfig yet (same ARN or API
endpoint), each pinned to the profile that found it. hodor uses one profile per account. With
`--role`, it picks the account's profile with the first listed role that exists. Without
`--role`, hodor asks in a terminal which role to use for each account that has several (with
an offer to reuse that choice for the other accounts that have the same role). Outside a
terminal it skips and lists those accounts rather than guess. Accounts whose
role may not list clusters are counted, not reported as errors. Existing entries are never
changed. New contexts are named after the cluster ARN.

| Flag | Meaning |
| --- | --- |
| `-r`, `--region R1,R2` | regions to scan (repeatable; default: each profile's region) |
| `--role NAME` | roles to use, in order of preference (repeatable) |
| `--filter TEXT` | only profiles whose name contains TEXT |

```sh
hodor kubeconfig sync --role SRFullAdmin -r eu-central-1,eu-west-1 --dry-run
```

#### `hodor kubeconfig` (no subcommand)

Fix existing entries: every `aws eks get-token` user with an `AWS_PROFILE` env var gets that
profile as `--profile` instead. If a profile (from env or an existing `--profile`) is not in the
AWS config, hodor pins the one SSO profile with the same account ID and role name instead. That
covers, for example, Granted-style `acme-dev.Admin.111111111111` names after you switch to
`hodor sync` profiles. Run it after `aws eks update-kubeconfig`. `hodor doctor` warns when it is
needed.

### `hodor login`

Sign in to the SSO portal with the device authorization flow and cache the token in
`~/.aws/sso/cache`, shared with the AWS CLI. Without flags, hodor uses the
`default_sso_session` setting, else the only sso-session in the config (or the only legacy
start URL).

| Flag | Meaning |
| --- | --- |
| `--session NAME` | the `[sso-session NAME]` to log in to |
| `--profile NAME` | log in to the SSO portal of this profile |
| `--no-browser` | print the verification URL to stderr instead of opening a browser |

```sh
hodor login --session example
```

### `hodor logout`

Revoke the SSO session at the portal, delete its token from `~/.aws/sso/cache`, and delete the
role credentials cached for every profile of that session. Other AWS CLI sessions in the cache
are left alone. Shells that already assumed a role keep their variables until you run
`hodor -u` in them.

| Flag | Meaning |
| --- | --- |
| `--session NAME` / `--profile NAME` | which session to log out of |
| `--all` | every SSO session in the config, plus all cached role credentials |
| `--no-revoke` | do not contact the portal (local cleanup only) |

```sh
hodor logout --all
```

### `hodor profiles`

List the SSO profiles in the AWS config as a NAME/ACCOUNT/ROLE/REGION table.

- `--json`: print a JSON array
- `--recent`: only recently used profiles, most recent first

```sh
hodor profiles --recent
```

### `hodor setup`

Ask for your SSO start URL, SSO region, a session name and a default region; add an
`[sso-session NAME]` for it to the AWS config (backed up to `<config>.hodor-backup-<timestamp>`
first); then log in and run `hodor sync`. A bare portal name such as `my-org` expands to
`https://my-org.awsapps.com/start`. Needs a terminal.

### `hodor status`

Alias: `hodor whoami`. Show the profile active in this shell, its account, role and region,
and how long the credentials remain valid. It reads only the environment and the AWS config,
and makes no network calls. Exits 1 when no profile is active.

- `--json`: print the status as JSON
- `--prompt`: print a compact segment such as `example-dev/ReadOnly-111111111111|37m` (or
  nothing when inactive) for your shell prompt. Exit status is 0 in this mode

```sh
hodor whoami
```

### `hodor sync`

Discover every account and role you can access through an sso-session, and write a profile for
each into the AWS config. Profiles are named `<accountName>/<roleName>-<accountId>` and are
written between `# BEGIN hodor managed profiles` and `# END hodor managed profiles`. Only that
block is rewritten. A role that a hand-written profile already covers is skipped and reported.
Before writing, hodor backs up the config to `<config>.hodor-backup-<timestamp>`. You need a
valid SSO token; in a terminal, hodor offers to log in when it has expired.

When SSO no longer returns some managed profiles, sync asks about each one in a terminal:
`y` removes it, `n` (the default) keeps it, `all` removes it and all remaining ones. Outside a
terminal, or with `--dry-run`, they are kept and listed; `--prune` removes them all without
asking.

| Flag | Meaning |
| --- | --- |
| `--dry-run` | print what would change to stderr, write nothing |
| `--session NAME` | sso-session to sync (default: `default_sso_session`, else the only one) |
| `-r`, `--region REGION` | region for generated profiles (default: `default_region`, else the session's `sso_region`) |
| `--prune` | remove managed profiles that SSO no longer returns |
| `--adopt` | move covered hand-written profiles into the managed block under the generated name |

```sh
hodor sync --dry-run --prune
```

### `hodor version`

Print the version, commit and build date (also `hodor --version`).

## Using hodor as credential_process

Tools that read `~/.aws/config` themselves (the AWS CLI, SDKs, Terraform, …) can get role
credentials from hodor without the shell wrapper. Add a profile that calls `hodor creds`:

```ini
[profile example-dev-cp]
credential_process = hodor creds example-dev/ReadOnly-111111111111
region = eu-central-1
```

```sh
AWS_PROFILE=example-dev-cp aws sts get-caller-identity
```

If Homebrew's `bin` directory is not on the `PATH` that the tool uses, give the full path
(`/opt/homebrew/bin/hodor` on Apple silicon, `/usr/local/bin/hodor` on Intel). When the SSO
session has expired and a terminal is attached, `hodor creds` starts a login. Otherwise it
fails with a hint to run `hodor login`.

## Colours and theme

hodor uses colour only when it writes to a terminal. Pipes, files and logs get plain text.

- `HODOR_COLOR=auto|always|never` sets the mode. `auto` (the default) colours a stream only
  when it is a terminal, `always` forces colour even into pipes, and `never` turns it off.
- `NO_COLOR` is supported: any non-empty value turns colour off (see
  [no-color.org](https://no-color.org)). `TERM=dumb` also turns it off, unless the `color`
  setting says otherwise.
- To turn colour off permanently, run `hodor config set color never`.
- Precedence: `HODOR_COLOR` > `NO_COLOR` > the `color` setting > `auto`.

Machine output is never coloured, whatever the mode: `--json` output, `hodor status --prompt`,
`hodor creds`, `hodor init`, and the stdout that the shell wrapper evals.

Why the name? Hodor held the door, and this tool holds the door between your shell and your
AWS accounts. Try `hodor hold-the-door` for the full story, or `hodor hold-the-door --quote`
for a one-liner.

## Environment variables

Read by hodor:

| Variable | Default | Meaning |
| --- | --- | --- |
| `AWS_CONFIG_FILE` | `~/.aws/config` | AWS config file to read (and, for `sync`, write) |
| `HODOR_HOME` | `~/.hodor` | hodor's own directory (settings, state, file credential cache, browser profiles) |
| `HODOR_SSO_CACHE_DIR` | `~/.aws/sso/cache` | SSO token cache directory |
| `HODOR_CREDS_BACKEND` | Keychain | set to `file` to cache role credentials in `$HODOR_HOME/cache/creds` instead of the Keychain |
| `HODOR_COLOR` | `auto` | colour mode: `auto`, `always` or `never`; overrides `NO_COLOR` and the `color` setting |
| `NO_COLOR` | unset | any non-empty value turns colour off ([no-color.org](https://no-color.org)) |

Exported by `hodor <profile>` (and set for the child by `hodor exec`):

| Variable | Value |
| --- | --- |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` | the temporary role credentials |
| `AWS_CREDENTIAL_EXPIRATION` | expiry time (RFC 3339) |
| `AWS_PROFILE` | the real profile name (never the alias) |
| `AWS_REGION`, `AWS_DEFAULT_REGION` | the resolved region |
| `HODOR_ACTIVE_PROFILE` | the profile hodor assumed, used by `hodor status` |

With `--profile-only`, only `AWS_PROFILE`, `HODOR_ACTIVE_PROFILE` and the region variables are
set. `hodor -u` unsets all of them. `HODOR_SHELL` is set internally by the shell wrapper, so
do not set it yourself.

## Files and security notes

| Path | Contents |
| --- | --- |
| `~/.aws/config` | your profiles. `hodor sync` only rewrites its managed block and backs up the file first |
| `~/.aws/sso/cache/` | SSO tokens, shared with the AWS CLI v2. hodor keeps its own client registration there too |
| macOS Keychain, service `hodor` | cached role credentials, one item per profile |
| `~/.hodor/config` | settings and aliases |
| `~/.hodor/state.json` | recently used profiles |
| `~/.hodor/cache/creds/` | role credentials, only with `HODOR_CREDS_BACKEND=file` |
| `~/.hodor/browser-profiles/` | per-profile browser data for `console --isolate` |
| `~/.hodor/console-sessions.json` | until when each isolated console session is valid (no credentials) |

- hodor creates its cache and state files with mode `0600` in directories with mode `0700`,
  and writes them atomically. `hodor doctor` warns when permissions are looser and prints the
  `chmod` fix.
- hodor never logs secrets or token contents. Error messages are scrubbed of credentials and
  sign-in URLs. When hodor stores credentials in the Keychain, it passes the secret on stdin
  to `/usr/bin/security`, not as a command-line argument.
- The only output that contains secrets is output you ask for: `hodor creds`, `console --url`
  (a sign-in token), and the `export` lines that the shell wrapper evals.
- `hodor logout` removes the SSO token and cached role credentials. Shells that already
  assumed a role keep their variables until `hodor -u` or until the credentials expire.

## Troubleshooting

**Start with `hodor doctor`.** It checks the binary, the AWS config, the shell wrapper line,
SSO tokens and file permissions, and prints a `fix:` line for each problem.

- **`hodor <profile>` prints `export …` lines, or does not change the shell.** The shell
  wrapper is not loaded. Add the [`hodor init`](#shell-setup) line to your rc file and restart
  the shell. `type hodor` should say it is a shell function.
- **`command not found: compdef`** (zsh). An older setup loaded completion before `compinit`
  had run. Make sure `compinit` runs before the `eval "$(command hodor init zsh)"` line, and
  that you use the line exactly as shown (the current init output checks for `compdef` first).
- **No TAB completion in bash.** Install and load bash-completion before the `hodor init`
  line.
- **Expired session / "run `hodor login`".** The SSO token has expired. Run `hodor login`
  (or `hodor login --session <name>`). In a terminal, `hodor <profile>` starts the login
  for you.
- **Credentials about to expire.** The wrapper warns when fewer than 5 minutes are left. Run
  `hodor <profile>` again to refresh, or use `--profile-only` so SDKs refresh from the SSO
  token themselves.
- **`unknown profile`.** Check `hodor profiles` and `hodor alias list`. Run `hodor sync`
  when new accounts or roles have been assigned to you.
- **`sync` needs a session.** With more than one sso-session, pass `--session` or set
  `hodor config set default_sso_session <name>`.
- **Garbled escape codes in logs.** Something forced colour into a file or CI log. Set
  `HODOR_COLOR=never` (or `NO_COLOR=1`), or run `hodor config set color never`.

## Development

You need Go (see `go.mod`) and macOS.

```sh
make build       # bin/hodor, version from git describe
make fmt-check   # gofmt check
make vet         # go vet ./...
make snapshot    # local GoReleaser build into dist/, publishes nothing
make install     # install the binary
```

When you try commands during development, point hodor away from your real files:

```sh
export AWS_CONFIG_FILE=$PWD/testdata/aws_config
export HODOR_HOME=$PWD/.scratch/home
export HODOR_SSO_CACHE_DIR=$PWD/.scratch/sso-cache
export HODOR_CREDS_BACKEND=file
```

The release process for maintainers (tags, GoReleaser, the Homebrew tap) is in
[RELEASING.md](RELEASING.md).

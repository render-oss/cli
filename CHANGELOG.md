# Changelog

## [2.46.1] - 2026-12-22

### Changed

- `render sandbox-groups credentials --help` and `render sandbox-groups credentials create --help` no longer say that creating a credential requires an admin

## [2.46.0] - 2026-12-21

### Added

- Alpha: `render shared-filesystems delete` (alias `render sfs delete`) to delete a shared filesystem by ID or name. It previews the filesystem by default; pass `--confirm` to delete
- `render workflows dev` accepts zstd-compressed workflow step payloads

### Changed

- `render sandboxes create --help` now lists the `32c-128g` sandbox plan

## [2.45.0] - 2026-12-17

### Added

- `render workflows dev` now runs flows that call `ctx.wait_for_signal` / `ctx.waitForSignal`. The run pauses until you send a signal with `render workflows signals send --local`
- `render workflows signals send` is now listed in `render workflows --help`. Use it to send a signal to a flow run waiting on `ctx.wait_for_signal` / `ctx.waitForSignal`
- `render postgres create --version 19` creates a Postgres 19 database
- Postgres details now include the database's minor version

### Changed

- **Breaking:** Removed `--region` from `render sandboxes create`. The flag never had an effect: a sandbox runs in its group's region

## [2.44.0] - 2026-12-14

### Added

- Alpha: `render blueprints list`, `create`, `plan`, `approve`, and `update` to manage Blueprints. The `render ea blueprints` commands still work

### Changed

- `render sandboxes create` accepts `--shared-filesystem` more than once to mount several shared filesystems

## [2.43.0] - 2026-12-09

### Changed

- `render workflows create` now creates the workflow without opening the form when you pass all required flags (`--name`, `--repo`, `--runtime`, `--build-command`, `--run-command`) or `--confirm`
- `render workflows create` now prints the new workflow's Dashboard URL
- `render workflows init` now makes an initial commit on `main` in the new project. If git has no `user.name` or `user.email`, it skips the commit and lists the commands to run
- `render workflows init` next steps now include commands to push the repo (`gh repo create` if `gh` is installed, otherwise `git remote add` and `git push`), `render login` if you aren't logged in, and `--root-directory` on the printed `render workflows create` command when the project isn't at the repo root

## [2.42.0] - 2026-12-08

### Added

- `render ea blueprints list` to list the Blueprints in the active workspace (public alpha)
- `render workflows dev` now runs flows that call `ctx.sleep` and `ctx.invoke`. Sleeps run in real time, as on Render. A run that is sleeping or waiting on invoked tasks has the `paused` status, and the terminal shows `sleeping until <time>` or `waiting on <child run IDs>`

### Changed

- `render workflows dev` now records the completion order of concurrent steps from current Workflows SDKs, so a replayed flow sees its async steps complete in the same order
- Updated Go to 1.27.5

### Fixed

- `render skills list` no longer panics with `--output` or without a TTY
- Without a TTY, bare `render skills` now prints help, `render skills remove` asks for `--skill` or `--all`, and `render skills update` exits with an error that points to `render skills install`, instead of panicking

## [2.41.1] - 2026-12-03

### Fixed

- `render workflows dev` now validates request hosts and origins to block DNS rebinding and cross-origin browser access to the local workflow API

## [2.41.0] - 2026-12-03

### Added

- Alpha: `render shared-filesystems create` (alias `render sfs create`) to create a shared filesystem by name. Running it again with the same name doesn't create a duplicate
- `--manifest` on `render workflows versions release` to wait for the release, then print its source commit and registered flows

### Changed

- `render sandboxes create --idle-timeout` now accepts 60 through 86400 seconds (was 300 through 86400)

### Fixed

- `render workflows versions release --wait` now waits for the version the release created, instead of possibly returning a ready version from a different release or workflow
- A workflow release now fails if it resolves a different commit than the full SHA passed to `--commit`

## [2.40.0] - 2026-11-30

### Added

- Alpha: `render sandboxes ports expose <sandboxId> <port>` to make a sandbox port reachable at a public URL. A sandbox can expose up to 10 ports
- Alpha: `render sandboxes ports hide <sandboxId> <port>` to remove a port's public URL and close its open connections
- Alpha: `render sandboxes ports list <sandboxId>` to list a sandbox's exposed ports and their URLs
- Alpha: `--expose-ports` on `render sandboxes create` to expose ports when the sandbox starts. The output lists each port's URL
- Alpha: `--shared-filesystem` on `render sandboxes create` to mount a shared filesystem in the new sandbox
- Alpha: `render shared-filesystems list` (alias `render sfs list`) to list the active workspace's shared filesystems

## [2.39.0] - 2026-11-24

### Added

- `render sandboxes suspend <sandboxId>` to suspend a running sandbox. Pass `--wait` to wait until the sandbox is suspended, up to 60 seconds

### Changed

- Paragraphs in `--help` menus now wrap to the terminal width.

## [2.38.0] - 2026-11-19

### Added

- `render sandbox-groups environment set <group> <environment>` to put a sandbox group in a project environment or move it to another one
- `render sandbox-groups environment remove <group>` to take a sandbox group out of its project environment
- `--environment` on `render sandbox-groups create` to create a sandbox group in a project environment
- `render workflows flows runs steps attempts list` and `show` to inspect inline flow step attempts
- A notice after a command when a newer release is available, at most once a day. It goes to stderr and doesn't show in scripts, CI or structured output

### Changed

- Interactive workflow views show friendly run status labels, such as Queued and In Progress. JSON, YAML, text output and `--status` still use the API values

### Fixed

- A request that fails with a 429 shows the API's error message, for example when a sandbox group has too many image imports in progress

## [2.37.0] - 2026-11-16

### Added

- `render sandbox-groups images list` lists a sandbox group's images, with `--name` and `--status` filters
- `render sandbox-groups images delete` to delete a sandbox image. It previews by default; pass `--confirm` to delete. An image that sandboxes or snapshots still use can't be deleted, and the error names them
- `render workflows dev` now runs durable workflows that use inline steps and detached tasks, and replays a workflow after its process crashes. Flow steps are logged as they start, retry, complete, or fail
- `--local` on `render workflows flows list` to list flows registered with the `render workflows dev` server

### Changed

- `render sandboxes list` now opens an interactive list in a terminal. Pass `--output text` for the previous table output
- `render workflows tasks list --local` no longer lists flows; use `render workflows flows list --local`
- Updated Go to 1.27.4

### Fixed

- Service commands no longer fail with API tokens that can't read the service's project or environment, such as tokens scoped to `services.read_write`
- In `render workflows dev`, a canceled subtask now reports an error to its parent instead of appearing to still run

## [2.36.0] - 2026-11-06

### Added

- `--name` on `render sandboxes create` to label a sandbox. `render sandboxes list` shows a NAME column, and `--name` filters by exact name
- `render sandbox-groups delete` to delete a sandbox group. It previews by default; pass `--confirm` to delete
- `render sandbox-groups default set` to make a sandbox group the workspace's default
- `render sandbox-groups credentials` commands (alpha) to create, list, get, update, delete, and restore brokered credentials, list their versions, and write a new secret value. The gateway injects each secret into matching outbound requests
- Selecting a workflow in `render workflows list` now offers its flows as well as its tasks

### Changed

- `render workflows flows list` and the interactive `render workflows tasks list` now show only each workflow's default version. Pass `--all-versions` to include every version
- `render workflows flows list` now opens an interactive table in an interactive terminal. Select a flow to view its runs or start a run, and select a run to view its logs or results
- `render sandboxes create --timeout` help no longer mentions a 24-hour cap for Hobby workspaces. Every workspace gets a 24-hour default, up to 30 days, and `0` for no timeout

### Fixed

- Commands on a terminated or errored sandbox now explain that it ended, and when
- `render sandboxes create --from` with a malformed snapshot ID now explains the expected format
- Paging back to a previous page in interactive tables now works
- Canceled task runs now show a fixed log window in interactive mode instead of tailing forever

## [2.35.0] - 2026-11-02

### Added

- `render ea blueprints create`, `plan`, `approve`, and `update` commands (public alpha) to create Blueprints, preview and apply infrastructure changes, and update Blueprint settings
- `render workflows flows` commands to list and get flows, start, list, show, and cancel flow runs, and inspect their steps

### Fixed

- Top-level empty lists now print as `[]` instead of `null` in JSON and YAML output
- Starting a task or flow run with an unknown slug now explains the expected slug format and how to list available tasks or flows
- Updated `golang.org/x/net` to address upstream security advisories

## [2.34.0] - 2026-10-29

### Added

- `render sandbox-groups images import` (with `--wait`) and `images get`, and `--image` on `render sandboxes create`, to start sandboxes from an imported OCI image

### Changed

- `render sandbox-groups builds` and `--build` on `render sandboxes create` are deprecated in favor of the images commands and `--image`. They still work; the `builds` commands print a deprecation notice
- `render sandboxes create --timeout=0` now creates a sandbox with no timeout. Omit `--timeout` to use the default of 24 hours

### Fixed

- Log output now strips terminal escape and control sequences from log messages, so log content can no longer move the cursor, erase lines, or write to the clipboard

## [2.33.0] - 2026-10-27

### Changed

- `render sandboxes create` and `sandboxes list` now take `--group`, matching the other sandbox commands

## [2.32.0] - 2026-10-27

### Added

- `render sandbox-groups create` to create a new sandbox group
- `--sandbox-group` on `render sandboxes create` and `sandboxes list` allows you to specify a sandbox' group at creation time, or filter by group
- `--wait` on `render sandboxes create` and `sandboxes snapshots create`

### Changed

- **Breaking:** Sandbox commands moved out of early access: `render ea sandboxes` is now `render sandboxes`, and `render ea sandbox-groups` is now `render sandbox-groups`

### Fixed

- Updated Go to 1.27.3

## [2.31.0] - 2026-10-21

### Added

- `render ea sandboxes create --idle-timeout` to set how many seconds of inactivity suspend a sandbox (300 through 86400); pass `--idle-timeout=0` to disable automatic idle suspension. Sandbox detail output now shows the idle timeout

### Changed

- `render ea sandboxes list` text output now shows each sandbox's network policy and allowed domains
- `render ea sandboxes create --plan` accepts any plan name and leaves validation to the API

### Fixed

- `render ea sandboxes list --status` help text now lists every status, including `suspending`, `suspended`, and `resuming`

## [2.30.0] - 2026-10-18

### Added

- `render ea sandboxes create --allow-egress-https DOMAIN` to allow outbound HTTPS to specific domains. Repeat the flag for multiple domains. This sets the `allow-list` network policy if no policy is specified.
- `render ssh` now supports non-interactive use. It sends SSH output without formatting and returns the SSH process exit code.

### Changed

- Sandbox detail output now shows the network policy and allowed destinations

### Fixed

- `render ssh` now connects to the instance selected in the interactive menu
- `render ea sandboxes list --all` now includes sandboxes with the `suspending` status
- Updated Go dependencies, including `golang.org/x/crypto` and `golang.org/x/net`

## [2.29.0] - 2026-10-12

### Added

- `render ea sandboxes snapshots create --name` to name a snapshot, so you can refer to it by name instead of its `snp-` ID; snapshot list and detail output now show the name
- `render ea sandboxes create --from` to start a sandbox from a snapshot by name or ID
- `render workflows dev` now gives each local task its run ID, root run ID, and parent run ID, matching what tasks receive when running on Render (requires Python or TypeScript SDK v1.2.0+)

### Changed

- `render workflows versions list` text output now includes each version's name and status
- `render workflows tasks list` text output now includes each task's workflow ID and version ID
- `render skills install` has a simpler interface when using our recommended defaults (install all skills for all agents)
- `render --help` now points AI agents to `render skills install`

### Fixed

- `render logs --tail` in text and JSON output now reconnects when the connection drops or stops responding, instead of exiting
- `render logout` now shows the error and a corrected dashboard link when it can't revoke your CLI token
- Updated Go to 1.27.2

## [2.28.0] - 2026-09-10

### Added

- `render ea sandboxes snapshots delete` command to delete a sandbox snapshot

### Changed

- `render whoami` now includes your user ID
- `render whoami` now supports JSON and YAML output via `--output`

### Fixed

- CLI help text now wraps to the terminal width (up to 80 columns) instead of wrapping twice in narrow terminals

## [2.27.0] - 2026-09-08

### Added

- `render ea sandboxes snapshots create` command to snapshot a running sandbox
- `render ea sandboxes snapshots get` command to fetch details of a sandbox snapshot
- `render ea sandboxes snapshots list` command to list the snapshots in a sandbox group
- `render ea sandboxes create --snapshot-id` to restore a new sandbox from a snapshot

### Changed

- `render blueprints validate` now reports the workflows in a Blueprint

### Fixed

- Updated `golang.org/x/crypto` to address an upstream security advisory

## [2.26.0] - 2026-09-01

### Added

- The CLI now collects usage data on commands and performance; no sensitive data is collected. Learn more at https://render.com/docs/cli#usage-telemetry, or opt out by setting `DO_NOT_TRACK=1` or `RENDER_CLI_DISABLE_ANALYTICS=1`
- Manage the Render Postgres connection pool with `render postgres create` or `render postgres update` by passing `--connection-pool=none` or `--connection-pool=pgbouncer`; Postgres detail output now shows the current connection pool mode

## [2.25.0] - 2026-08-27

### Changed

- Postgres and Key Value interactive plan pickers now list Render's new compute plans (e.g. `2c-8g` for Postgres, `1g` for Key Value); the previously advertised names remain valid input
- `render blueprints validate` now exits with status code 1 if the blueprint is invalid for all `--output` modes
- CLI help now recommends `RENDER_CLI_CONFIG_DIR` for overriding the Render CLI config directory

### Fixed

- OAuth token refresh requests no longer block CLI commands indefinitely

## [2.24.0] - 2026-08-19

### Changed

- Windows release archives now contain `render.exe` instead of `cli_v<version>.exe`

## [2.23.0] - 2026-08-17

### Added

- Added support for shell completions. Use `render completion [shell]` to enable them (e.g. `render completion zsh >> ~/.zshrc`)
- New `RENDER_CLI_CONFIG_DIR` environment variable to override the directory the CLI reads and writes its files in, replacing `~/.render`. This is now preferred over `RENDER_CLI_CONFIG_PATH` which will be deprecated in a future release.

### Fixed

- `render login` now keeps waiting for authentication when the browser can't be opened automatically (e.g. missing `xdg-open`) instead of aborting; open the printed URL manually to finish logging in
- Rate-limited API responses now report a "too many requests" error instead of "unknown error"

## [2.22.0] - 2026-07-21

### Added

- Key Value commands now display persistence mode and support setting it when creating or updating an instance

### Fixed

- `render workflows create --repo <local-path>` now resolves local repositories correctly in interactive mode

## [2.21.0] - 2026-06-29

### Added

- Key Value commands are now generally available as top-level `render keyvalues` commands, with `render kv` as a shorthand alias
- Postgres commands are now generally available as top-level `render postgres` commands, with `render pg` as a shorthand alias
- `render services delete` command to delete services from the CLI
- `render ea sandbox` commands to create, list, stop, and run commands in sandboxes

### Changed

- Key Value JSON and YAML output now uses consistent `data` and `meta` envelopes with flattened resource fields across `get`, `create`, `list`, `update`, `delete`, `suspend`, and `resume`; `update` output includes a diff of changed fields
- Postgres JSON and YAML output now uses a slimmer resource-focused contract across `get`, `create`, `list`, `update`, `delete`, `suspend`, and `resume`; `update` output includes before/after details for changed fields
- Key Value and Postgres text detail output now includes workspace, project, and environment context when available
- Key Value and Postgres text detail output now explains when an empty IP allow list blocks external connections
- `render ea sandbox exec` now streams stdout and stderr by default and propagates the remote command exit code

### Fixed

- `render services update` now applies supported service updates instead of returning unchanged service data
- Workflow create and task run forms now validate required fields inline in interactive mode
- Updated `go-git` to address upstream security vulnerabilities

## [2.20.0] - 2026-06-04

### Added

- `render ea pg list` command to list Postgres databases in a workspace, project, or environment
- `render ea pg get` command to fetch details of a Postgres database
- `render ea pg update` command to update a Postgres database
- `render ea pg suspend` and `render ea pg resume` commands to suspend and resume a Postgres database
- `render ea pg create` now offers an interactive wizard when run without `--confirm` in interactive output mode

### Changed

- **Breaking:** `render ssh --ephemeral` now accepts `--plan` instead of `--size` to choose the instance type (e.g. `--plan standard`)

## [2.19.0] - 2026-05-28

### Added

- `render ea pg create` command to create a Postgres instance from the CLI
- `render ssh --ephemeral` accepts `--size` to choose the plan for the ephemeral instance (e.g. `--size standard`)

### Changed

- Runtime CLI command errors no longer print command usage/help text after the error

## [2.18.0] - 2026-05-21

### Added

- `render ea kv` commands to create, get, list, update, delete, suspend, and resume Key Values. Key Value itself is generally available. We will promote `kv` out of the `ea` namespace once we stabilize the interface.
- `workflows dev` loads environment variables from a `.env` file in the current directory by default, and supports `--env-file` (repeatable) to load specific files
- Workflow task input field now expands to 15 lines, supports opening in `$EDITOR` via `ctrl+e`, and validates JSON before submission

### Changed

- `render ssh --ephemeral` uses the per-shell id returned by the API as the SSH username, supporting single-use ephemeral shells

### Fixed

- Fixed users being prompted to log in again when authenticated but no active workspace was set

## [2.17.0] - 2026-05-13

### Added

- `render logout` command to revoke the stored OAuth token and clear local CLI credentials/settings

### Changed

- Local `workflows dev` now retries failed task runs according to task retry configuration
- Nest workflow task-run commands under `workflows tasks runs`, with `workflows start` and `workflows cancel` shortcuts for common operations
- Previous workflow task-run commands remain available as hidden deprecated aliases

## [2.16.0] - 2026-04-29

### Added

- `render workflows create` command to create new workflows from the CLI
- `render workflows runs cancel` command to cancel a running task
- `workflows create --repo` accepts a local directory path (e.g., `--repo .`)
- `workflows init` prints the dependency install command when the user skips running it
- `workflows init` next steps include a ready-to-copy `workflows create` command for deploying the scaffolded workflow

### Changed

- Aligned all commands with the new CLI style guide for consistent help text and output formatting
- Cleaner spacing in `objects`, `skills`, `workflows`, and `tasks` list output
- `workflows init` now installs dependencies and initializes a Git repo by default when run with `--confirm` or in non-interactive output (pass `--install-deps=false` or `--git=false` to opt out)
- Style and language tweaks to `workflows init` prompts
- Removed clickable URL from `workflows dev` startup output
- Sorted task list output in the local `workflows dev` server

### Fixed

- Interactive forms (e.g. `services create`) now scroll in terminals shorter than the form
- Fixed form views flashing leftover form data during the loading transition
- Fixed `Enter` submitting forms on first pass (now, advances between fields)
- Fixed forms appearing blank when navigating back after submitting
- Fixed workflow task logs getting cut off at start or end of task execution window

## [2.15.1] - 2026-03-27

### Fixed

- Fixed CLI flag parsing to handle undefined flags gracefully instead of failing
- Fixed a bug where workflow development mode was not properly filtering task runs

## [2.15.0] - 2026-03-23

### Added

- `services update` command to update service configuration (name, branch, image, build/start commands, auto-deploy, and more)
- Input validation for `postgres create` and `postgres update` commands

### Changed

- `workflows init` defaults the Git repository branch to `main`
- `workflows init` now generates `.gitignore` and `.env.example` files when the template doesn't include them

### Fixed

- Fixed object ID validation accepting IDs with extra characters prepended (e.g., `xsrv-...`)

## [2.14.0] - 2026-03-13

### Added

- Support for IP allow list, previews, and additional service fields in `services create`
- `workflows init` command for scaffolding new workflow projects from templates
- Added local workflows task output to local task server logs

### Changed
- Reformatted CLI help output with new visual styles

### Fixed
- Fixed flag parsing to preserve user intent by treating unset flags as nil
- Fixed local workflows task runs not being visible in interactive list

## [2.13.0] - 2026-03-9

### Added

- `services create` command to create services via the CLI

## [2.12.0] - 2026-03-05

### Added

- Support for paginated workflows task run listing
- Handle `succeeded` workflows task run status

### Changed

- Renamed "task identifier" / "task ID" to "task slug" in error messages and help text for workflows

## [2.11.0] - 2026-03-03

### Added

#### Workflows
- `render workflows list` interactive palette for browsing and managing workflows
- Support for named-parameter (object) input for task runs (Python workflows only)

#### Early Access
- `render ea objects delete` supports deleting multiple objects

### Changed

#### General
- Skip auth and workspace selection prompts for `--local` commands

#### Workflows
- **Breaking:** Promoted workflows commands from `render ea` to `render workflows`
- **Breaking:** Moved `taskruns start` to `tasks start`
- **Breaking:** Renamed `taskruns` command to `runs`
- Moved local development `dev` command from `workflows tasks` to `workflows`
- Skip version selection step in interactive task navigation (use most recent version)
- Use compact tables for workflows task and task run lists
- Improved `tasks dev` startup output

### Fixed

#### General
- Show loading spinner in content pane only, keeping header and footer visible

#### Workflows
- Fixed `--wait` on `versions release` to poll until completion
- Fixed `tasks dev` hang when start command is invalid or crashes
- Fixed local task run input display and interactive mode bugs
- Fixed local `taskruns list` when no task id specified or id is a slug
- Fixed local dev server generating UUIDs instead of XIDs for task IDs
- Fixed local dev server logs endpoint returning incorrect response format
- Fixed referencing local dev server tasks by slug only
- Fixed malformed format string in `taskruns show -o text`
- Fixed "service id" error typo when validating TaskRunInput
- Fixed missing parent and root task ids in local task runs
- Fixed local dev server returning task runs with `attempts: null`
- Fixed error message when starting a task run for a nonexistent task in local dev

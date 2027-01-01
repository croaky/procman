# procman

`procman` is a process manager for local development on macOS.

Install:

```bash
go install github.com/croaky/procman@main
```

Define your process definitions in `Procfile.dev`. For example:

```txt
clock: go run ./cmd/jobs -clock
esbuild: ./bin/build-js -watch
jobs: go run ./cmd/jobs -workers
www: go run ./cmd/www
```

Run processes by naming them in a comma-delimited list:

```bash
procman esbuild,www
```

You must list at least one process.
There are no options or flags.

The output from multiple processes will be combined. For example:

```txt
esbuild | watching...
www     | listening on http://app.localhost:3000
```

`procman` will run its processes until it receives a SIGINT (`Ctrl+C`),
`SIGTERM`, or `SIGHUP`.

If a process without a watch annotation finishes, `procman` sends a `SIGINT`
to all remaining running processes, waits 5s, and then sends a `SIGKILL` to
all remaining processes. A process with a watch annotation does not start
this shutdown when it exits.

`procman` runs exactly one process per definition.

A definition stops when its process group has no live process. This applies
to shutdown, to restart, and to a command that exits by itself. After 5s,
`procman` sends `SIGKILL` to the group.

It runs the processes in `Procfile.dev` "as-is";
It does not load environment variables from `.env` before running.

## File watching

Add `# watch: PATTERNS` to automatically restart a process when files change:

```txt
esbuild: ./bin/build-js -watch
www: go run ./cmd/www  # watch: **/*.go,**/*.sql,ui/views/**/*.hml
```

Patterns are relative to the directory containing `Procfile.dev`.
A pattern can start with `./`: `./**/*.go` and `**/*.go` match the same files.
Glob patterns support `*` (single directory) and `**` (recursive).
Directories matched by `.gitignore` are pruned, so build output doesn't
consume watch descriptors. `.git` and `node_modules` are pruned whether
or not `.gitignore` names them: a project that has stopped building with
npm drops the entry and leaves the tree on disk, and watching it costs
descriptors and, if anything in it is a stale symlink, an error.
A pruned directory also prunes every directory below it. One exception: a
`.gitignore` rule does not apply above the literal prefix of a pattern.
Thus `tmp/cache/**/*.go` watches `tmp/cache` when `.gitignore` names `tmp`.
Processes without a watch annotation run without file watching.
Changes are debounced (100ms) to avoid rapid restarts.
On change, procman sends SIGINT, waits for the process to exit, then restarts it.
Concurrent restarts are serialized per process to avoid races.

`procman` is distributed via Go source code,
not via a Homebrew package.

`procman` depends on:

- [creack/pty](https://github.com/creack/pty) for PTY interface
- [fsnotify/fsnotify](https://github.com/fsnotify/fsnotify) for file watching
- [bmatcuk/doublestar](https://github.com/bmatcuk/doublestar) for glob patterns

## Developing

`Checkfile` lists the checks CI runs. `AGENTS.md` gives the commands to
run before a commit, and the commit message rules.

## GitHub repo is a mirror

Development happens on [sockeye](https://sockeye.sh), a
self-hosted review and CI server, which holds in progress branches.
GitHub receives `main`.

## License

MIT

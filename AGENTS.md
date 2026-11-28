# Agents guide

procman runs the processes in `Procfile.dev` for local development and
combines their output. See `README.md` for the surface.

## Writing

Write every word in ASD-STE100 Simplified Technical English (STE):
Markdown docs, code comments, commit messages, change descriptions,
and replies in an agent conversation.
See <https://en.wikipedia.org/wiki/Simplified_Technical_English>.

STE is a controlled English for technical writing: one meaning per
word, one idea per sentence, and the actor named. It is not a house
style. It exists so every reader reads a sentence the same way. That
includes a tired reader, a reader in a second language, and an agent
that matches on words.

- One idea per sentence. Keep an instruction to 20 words and a
  description to 25.
- Active voice, present tense, and the actor named: say what acts,
  rather than writing "the token is refused".
- One word, one meaning. Keep a term the same everywhere rather than
  varying it for tone.
- Use the simple verb, not a noun made from it: "run the formatter",
  not "perform execution of the formatter".
- Cut what carries nothing: "simply", "just", "note that", "in order
  to".
- Put a warning or a limit before the step it applies to.
- STE limits a sentence, not a text. Keep each sentence short, but
  keep the sentence that defines a term or connects a cause to its
  effect.
- STE permits technical names. Name the process, the pattern, or the
  function, not a vague noun such as "the snapshot".

Apply it to prose, not to code: an identifier, a command, and a quoted
error message stay as they are.

## Architecture

One package at the repo root. `main.go` holds all of it: parsing the
procfile, starting each process under a pty, the shared fsnotify watcher,
and the restart path. `main_test.go` holds the tests, some of which build
the binary and run it.

## Platform

macOS is the only platform procman is for. It is a local development
tool, it is installed with `go install`, and nothing runs it on a server.
Where a design choice is forced, choose the one that is right on a Mac.

CI is Linux, though, so the tests run on Linux whether or not anybody
does. That is worth keeping rather than skipping the suite off darwin: it
has already caught two bugs that are wrong on both platforms and only
visible on one.

- fsnotify names an event under a watch on `.` as `./x` on inotify and
  `x` on kqueue, so a pattern like `*.rb` matched on a Mac and not on a
  runner. `relPath` cleans the path.
- Reading the master side of a pty returns `EIO` when the child closes
  the slave, which is every process exiting. Linux reports it, macOS does
  not, and procman was printing it as an error.

So a platform difference belongs in the code with a comment saying which
side does what. Do not reach for a build tag or `runtime.GOOS` to make a
test go away.

## Runtime dependencies

Use Go by default for repository programs and helpers. Keep shell glue
to Bash and standard Unix tools. Lua is allowed for Neovim configuration.
Dan may use Lua with Rex later; that is not approval to adopt Rex or
expand Lua into other tools. Write new owned tools and scripts in Go.
Do not add Python or a Node-family runtime, including
Node.js, npm, npx, Bun, or Deno. Ask Dan before adding another language
or runtime outside this stack.

Prefer the Go standard library and code Dan owns. His own Neovim Lua
scripts and modules do not approve third-party Lua packages.
`require` loads a module and does not download it. Do not add LuaRocks
packages, Neovim plugins, or other third-party packages in any language
without Dan's approval. Keep existing approved dependencies unless a
separate change authorizes their removal.

This rule covers app code, build tools, tests, fixtures that execute,
CI, deploys, ops, backups, recovery, and one-time migration scripts.
Inline commands, heredocs, and remote SSH commands have the same rule.
A helper outside the repo must not hide a required runtime.

Check a tool's runtime requirements before adding it. A tool that needs
Python or Node still adds that dependency when another package installs
it. A native executable does not require its implementation language's
compiler or runtime merely because it was built in Rust, Zig, or C.
Do not add those toolchains without Dan's approval.

Browser JavaScript and TypeScript are distinct from a host JS runtime.
Use the existing native Go build tools, not npm or a new JS runtime.
Source text used only as parser input is not an executable dependency.

Report existing violations. Their presence does not approve new uses.
Do not replace deployed helpers or remove packages without an approved
change. Explain any proposed exception and wait for Dan's decision.

## Checks

Pin every tool a check runs. Declare it with
`go get -tool <pkg>@<version>`, so `go.mod` and `go.sum` hold its
version and checksum, and run it as `go tool <name>`. Do not run
`go run pkg@latest` or `go install pkg@latest` in a `Checkfile`, a
script, or CI. A moving version makes the same commit pass one week
and fail the next, and it runs new tool code nobody reviewed. A pinned
tool changes in a change, where the diff shows the update and CI runs
it.

Keep the `tool` lines in `go.mod`, because no module requires procman.
A `go get -tool` can raise a requirement, and the build then links the
newer version. Keep the raise only when the tests pass and nothing
holds the old version on purpose. Otherwise, and in a library, put the
tools in a `tools.mod` and run them as
`go tool -modfile=tools.mod <name>`. The hml and uni repos show that
form.

Pin the tool, not its data. `govulncheck` reads the live vulnerability
database on every run, so the weekly scan still finds advisories
published after the commit. Never vendor or cache that data.

The root `Checkfile` is the list, and CI runs it on every push. Run the
same things before committing:

```sh
go tool goimports -local "$(go list -m)" -w .
go vet ./...
go test -trimpath -buildvcs=false -race -cover ./...
go tool deadcode -test ./...
git ls-files -z '*.go' | xargs -0 gopls check -severity=hint
dprint fmt
```

## Tests

`TestRestartOnFileChange` starts the real binary, so it waits on output
rather than on the clock. procman prints `watching N dirs` when the watch
is up and `restarting...` when it acts on an event; scan for the line.

A `time.Sleep` before an action the test then asserts on is a guess at
how long a loaded CI box takes, and it fails for the one reason the test
is not looking for: a write that lands before the watch exists produces
no event, and nothing writes again. When a wait times out, print what
procman said. A timeout with no output is a second run to learn anything.

## Commits

- Subject: `scope: imperative summary`, at most 72 characters, lowercase
  except proper nouns, no trailing period.
- The scope is what the change acts on: `proc:`, `watch:`, `test:`. Not
  `procman:` or `pman:`, because every commit here is procman.
- Each repo also uses these scopes: `security:` for a fix to a security
  finding, `deps:` for a dependency or the Go version, `doc:` for the
  docs, `todo:` for a plan, and `ci:` for the Checkfile and its checks.
- A change that acts on more than one area takes the scope whose
  behavior changed. Write two scopes, with a comma between them, only
  when each one changed: `proc, watch:`.
- The `merge:` line in the root `Checkfile` checks the change title at
  merge. It caps the text after the scope at 64 characters.
- Include _why_, not just _what_. Hard-wrap the body at 72.
- Write the subject for a teammate who has not read the code. Name the
  command, the flag, or the output, not a term the change makes up.
- Write the body as a change description (below). The first push of a
  branch with one commit copies the commit message to the change.
- Sign your work with a `Co-Authored-By` trailer at the end of the
  message, after a blank line. A trailer on the line after the subject
  becomes part of the subject.

## Change descriptions

sockeye squashes a change into one commit whose message is the
change's title and description (`soc edit`). Write the description as
that commit message.

Write for an engineer reading it a year from now. They know Go and
Git. They did not see your conversation, and they do not have the diff
open.

Put the most important fact first. A reader who stops after any
paragraph has the most important part so far. Use this order, and
leave out a part that does not apply:

1. The need. Name who uses what, what went wrong or was missing, and
   what the change does about it.
2. What a user sees now. Name the command, the flag, or the output.
   Say what stops happening and what a user does differently. If no
   user sees the change, say what it protects: a test, a release, or a
   cost.
3. How it works. Name each part at its first mention, with its
   kind: "the `matchPatterns` Go function", "the `lint` check".
   Give the cause of a bug or the rule a feature applies, and the
   numbers that size the effect.
4. Next steps: a command to run, a follow-up plan by its path, or a
   known gap.

Most changes fit in three to five short paragraphs. To keep a
description short and clear:

- Define a project term at its first use, or use a plainer word.
- Leave out file lists, line counts, and code sizes. The diff shows
  them.
- Leave out what a reader of `main` cannot use: options you did not
  take, each edge case the tests cover, and "tests pass". Put a design
  argument in a code comment or a plan, and give its path.
- Use plain paragraphs. Git strips a `#` line as a comment, so a
  Markdown header disappears.
- Hard-wrap at 72 columns. Don't backslash-escape backticks. Use a
  quoted heredoc such as `<<'EOF'` with `soc edit`.
- Keep `Co-Authored-By` on the commits, not in the description. The
  merge collects the trailers from the commits it squashes.

## Changes

Work happens on a sockeye change: `soc checkout` allocates one and
prints a worktree. Push with `soc push --wait`, which waits for the
checks rather than sleeping and then reading. A `soc show` that lands
before the push is recorded reports the previous commit's checks, green,
about the wrong code. If `main` moved ahead, run `soc sync` to rebase the
change, then `soc push --force`. A plain push after a sync stops and says
so.

## Releases

sockeye is origin and holds no tags. Its merge mirrors `main` to
GitHub. croaky/laptop installs this command with
`go install github.com/croaky/procman@main` on each run of
`laptop.sh`, so a merge reaches the laptop on the next run with no
other step.

Do not publish a version tag. No module requires this command in
`go.mod`, so a version names nothing that Go must resolve. A tag also
changes `@latest`: Go resolves it to the highest tag, not to `main`, so
one release with no tag leaves `@latest` on an old build. Docs name
`@main`, never `@latest`.
<https://dancroak.com/go/checks#my-commands> gives the rule for each
kind of repo.

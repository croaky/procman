# Security

Tier: single-user local tool.

`procman` runs on a single developer's macOS workstation, reads
`Procfile.dev` from the current project directory, starts each listed
process under a pty, watches project files with `fsnotify`, and combines
their output on the terminal.

## Adversaries

1. A compromised dependency in `go.mod` that runs code during build,
   test, or execution.
2. Malformed `Procfile.dev` lines or watch patterns causing panics or
   orphaned child process groups on exit.

## Accepted risks

Resolve scanner findings in these areas as `accepted_risk` instead of
adding defensive code:

- **Executing commands from `Procfile.dev`**: Running the shell commands
  in the project's `Procfile.dev` is the explicit purpose of `procman`.
  The caller is responsible for running `procman` only in trusted
  repositories.
- **Local user compromise**: An attacker who already runs commands as
  the workstation user owns the process, environment, and files.
- **Terminal output from child processes**: `procman` streams child pty
  output directly to the caller's terminal.

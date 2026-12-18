# Workbench

Workbench keeps sample builds for a team in one place. See the
[installation guide](#installation) to set up a new machine, or jump to
[updating](#updating) if you already have it installed.

## Installation

![Workbench mark](assets/mark.svg)

Workbench has three builds: Linux AMD64, macOS ARM64, and Windows
AMD64. Pick the build that matches your machine, then unzip the archive.
On a team machine, keep the downloaded archive around until you have
confirmed the install works; it makes rolling back to the old version
easier.

### Linux and macOS

Move the executable to a folder on your PATH, such as
`$HOME/.local/bin`. If the folder is new, add it to your shell's PATH
and open a fresh terminal before running the example below.

### Windows

Put `workbench.exe` in a folder your user can write to. Add that folder
to your user PATH, then open a new PowerShell window so it picks up
the change.

### First run

Run `workbench --version` to confirm the terminal can find the binary.
Then run `workbench init` in an empty directory. On a work machine,
keep the resulting project separate from existing source checkouts.

## Updating

Replace the binary, then run `workbench --version` again. The update
does not change files in your project.

# Install Docmove

Grab the archive for your computer from [GitHub Releases](https://github.com/Rookyard/docmove/releases).
You don't need Go, an account, or an API key to run it.

| Computer | v0.1.2 download |
| --- | --- |
| Mac with an Apple chip (M1, M2, etc.) | `docmove_v0.1.2_darwin_arm64.tar.gz` |
| Intel Mac | `docmove_v0.1.2_darwin_amd64.tar.gz` |
| Linux on Intel or AMD | `docmove_v0.1.2_linux_amd64.tar.gz` |
| Linux on ARM64 | `docmove_v0.1.2_linux_arm64.tar.gz` |
| Windows on Intel or AMD | `docmove_v0.1.2_windows_amd64.zip` |

On macOS, **Apple menu → About This Mac** tells you which chip you have.
On Linux, `uname -m` shows `x86_64` or `aarch64` for the builds above.

## macOS or Linux

Open a terminal in the folder with your download. This example is for an Apple
silicon Mac; swap the archive name if you're on a different system.

```sh
mkdir docmove-bin
tar -xzf docmove_v0.1.2_darwin_arm64.tar.gz -C docmove-bin
cd docmove-bin
./docmove --version
```

## Windows

Extract the ZIP, open PowerShell in the extracted folder, and run:

```powershell
.\docmove.exe --version
```

## Run it on one of your repos

Put the binary in a folder on your PATH if you want to type `docmove` from
anywhere. Or run it by its full path and pass `--root` to point to your repo.
If that path has spaces, put quotes around it. You should see `docmove v0.1.2`
when you run the downloaded build with `--version`.

The examples in the [command guide](commands.md) use `docmove` for short.
If you haven't set up PATH, use `./docmove` or `.\docmove.exe` when the binary
is in your current folder.

## Build from source instead

You'll need Git and Go 1.25 or newer.

```sh
git clone https://github.com/Rookyard/docmove.git
cd docmove
go build -o docmove .
./docmove --version
```

On Windows use `go build -o docmove.exe .` and run `.\docmove.exe --version`.
A plain source build says `docmove dev`. To make numbered archives, run
`python3 release.py v0.1.2`. Each release includes a `checksums.txt` with the
SHA-256 hash of each download.

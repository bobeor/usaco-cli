# USACO CLI

Submit solutions to USACO and view judging results from your terminal.

## Install from a release

Download the binary for your operating system from the [Releases page](https://github.com/bobeor/usaco-cli/releases). Rename `usaco-cli-linux-amd64` to `usaco-cli` on Linux, or `usaco-cli-windows-amd64.exe` to `usaco-cli.exe` on Windows.

### Linux

Open a terminal in the directory containing the downloaded binary:

```sh
chmod +x ./usaco-cli
./usaco-cli
```

### Windows

Open PowerShell in the directory containing the downloaded binary:

```powershell
.\usaco-cli.exe
```

For either platform, you can place the binary in a directory on your `PATH` to run it from other directories without specifying its full path.

## Build from source

Install [Go](https://go.dev/dl/) 1.26.10 or newer and Git, then clone and build the project:

```sh
git clone https://github.com/bobeor/usaco-cli.git
cd usaco-cli
go build -o usaco-cli .
```

On Windows, use `go build -o usaco-cli.exe .` instead. Run the resulting binary as shown above. Go downloads the project dependencies during the build.

## Usage

On the first run, the CLI prompts for your USACO username and password, default language, and whether your solution filenames match problem IDs. Run it again to submit a solution. Credentials are stored as plaintext in your user configuration directory: typically `~/.config/usaco-cli/creds.json` on Linux and `%AppData%\usaco-cli\creds.json` on Windows. Protect this file.

The following examples use the Linux binary name. On Windows PowerShell, replace `./usaco-cli` with `.\usaco-cli.exe`.

```sh
# Submit a solution with an explicit problem ID
./usaco-cli -f solution.py -i 123

# Override the default language
./usaco-cli -f solution.cpp -i 123 -l cpp-17

# If filename matching was enabled, the filename supplies the problem ID
./usaco-cli -f 123.py

# Reset saved credentials and defaults
./usaco-cli --login

# Show available flags
./usaco-cli -h
```

Supported language values are `c`, `cpp-11`, `cpp-17`, `java`, `python2`, and `python3`. The long forms of the submission flags are `--file`, `--cpid`, and `--language`.

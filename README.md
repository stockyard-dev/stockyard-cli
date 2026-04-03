# Stockyard CLI

Command-line tool to install, start, stop, update, and manage all 150 [Stockyard](https://stockyard.dev) tools from one place.

## Install

```bash
curl -fsSL https://stockyard.dev/cli/install.sh | sh
```

## Usage

```bash
# Browse available tools
stockyard list
stockyard search "error tracking"

# Install tools
stockyard install corral paddock saltlick seismograph
stockyard install --all

# Manage tools
stockyard start corral
stockyard stop corral
stockyard restart corral
stockyard start --all

# Status
stockyard status              # show all installed tools + running/stopped
stockyard status corral       # show one tool's health details

# Updates
stockyard update corral
stockyard update --all

# Logs
stockyard logs corral

# License (applies Pro to all tools)
stockyard license set SY-xxxxx
stockyard license show

# Info
stockyard list --installed
stockyard list --running
stockyard version
```

## How it works

- Single static binary (~7.5MB), no dependencies
- Installs tools from GitHub Releases to `~/.stockyard/bin/`
- Manages processes with PID tracking and health checks
- Stores config in `~/.stockyard/config.json`
- License key is passed to all tools via environment variable

## Configuration

All config lives in `~/.stockyard/`:

```
~/.stockyard/
  config.json          # license key, ports, settings
  bin/                 # installed tool binaries
  tools/               # metadata for each installed tool
  logs/                # stdout/stderr from managed tools
  data/                # data directories for each tool
```

## License

BSL 1.1 — same as all Stockyard tools.

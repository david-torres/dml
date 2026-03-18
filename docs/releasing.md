# Releasing dml

`dml` is ready for simple Linux binary releases directly from this repository.

## Local release build

Build versioned Linux archives and checksums:

```bash
make dist VERSION=v0.1.0
```

This produces:

- `dist/dml_v0.1.0_linux_amd64.tar.gz`
- `dist/dml_v0.1.0_linux_amd64.tar.gz.sha256`
- `dist/dml_v0.1.0_linux_arm64.tar.gz`
- `dist/dml_v0.1.0_linux_arm64.tar.gz.sha256`

Each archive contains:

- the `dml` binary with embedded version metadata
- `README.md`
- `LICENSE`

## Local install

For developers and package maintainers:

```bash
make install PREFIX=$HOME/.local
```

This installs `dml` to `$HOME/.local/bin/dml`.

## Public source install

The canonical module path is now:

```bash
github.com/david-torres/dml
```

Users can install directly with:

```bash
go install github.com/david-torres/dml/cmd/dml@latest
```

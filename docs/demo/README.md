# Demo

The demo GIF in the [README](../../README.md) is generated with [VHS](https://github.com/charmbracelet/vhs)
from `demo.tape`. With the dev cluster up and filled (`make docker-up && make seed`), run

```sh
make demo
```

or `./docs/demo/demo.sh` without `make`.

It builds ktea, runs it with an isolated configuration pointing at the dev cluster (see `config/`, your own
configuration is not used) and overwrites `demo.gif`. VHS is taken from the `PATH`, or from
nixpkgs when [nix](https://nixos.org) is installed.

| File | Purpose |
|------|---------|
| `demo.tape` | the tour: topics, record key search with preview, record details, consumer lag and a schema |
| `demo-jq.tape` | transformations: defining a jq filter and browsing the records with the preview (`make demo-jq`) |
| `config/` | the ktea configuration used for the demo |

The offsets and counts depend on the generated data, so they change slightly with every run.

The tapes record 2560x1440 at 30 fps with the JetBrains Mono font at size 16, which is about 240x65 cells. The record preview needs
a window of at least 140 columns, so keep that grid when changing the font size or the width.

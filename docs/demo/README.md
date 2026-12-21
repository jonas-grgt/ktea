# Demo

The demo GIF in the [README](../../README.md) is generated with [VHS](https://github.com/charmbracelet/vhs)
from `demo.tape`. With the dev cluster up and filled (`make docker-up && make generate`), run

```sh
make demo
```

or `./docs/demo/demo.sh` without `make`.

It builds ktea, runs it with an isolated configuration pointing at the dev cluster (see `config/`, your own
configuration is not used) and overwrites `demo.gif`. VHS is taken from the `PATH`, or from
nixpkgs when [nix](https://nixos.org) is installed.

| File | Purpose |
|------|---------|
| `demo.tape` | the tour: topics, records with preview, a record, consumer lag and a schema |
| `config/` | the ktea configuration used for the demo |

The offsets and counts depend on the generated data, so they change slightly with every run.

[![Latest Release](https://img.shields.io/github/release/jonas-grgt/ktea.svg)](https://github.com/jonas-grgt/ktea/releases)
[![Build Status](https://github.com/jonas-grgt/ktea/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/jonas-grgt/ktea/actions)
[![Go Coverage](https://github.com/jonas-grgt/ktea/wiki/coverage.svg)](https://raw.githack.com/wiki/jonas-grgt/ktea/coverage.html)

# 🫖 ktea - kafka terminal client

ktea is a tool designed to simplify and accelerate interactions with Kafka clusters.

If you're a **k9s** user, you'll love **ktea**!

![ktea demo](docs/demo/demo.gif)

![transformations demo](docs/demo/demo-jq.gif)

- *Multi-Cluster Support*: Seamlessly connect to multiple Kafka clusters and switch between them with ease.
- *Topic Management*: List, create, delete, and modify topics, including partition and offset details.
- *Record Consumption*: Consume records in text, JSON, and **Avro** formats, with powerful search capabilities.
- *Consumer Group Insights*: Monitor consumer groups, view their members, track and reset offsets.
- *Schema Registry Integration*: Browse, view, and register schemas effortlessly, with a compatibility check and a diff of every new version.
- *Kafka Connect Integration*: Create, clone, list, pause, resume, stop, restart, and delete connectors, view and edit their configuration and offsets, and unfold them to see the state of their tasks and why they failed.

## Contents

- [Using ktea](#using-ktea)
  - [Installation](#installation)
  - [Getting started](#getting-started)
  - [Configuration](#configuration)
  - [Connecting to clusters](#connecting-to-clusters)
  - [Navigation and key bindings](#navigation-and-key-bindings)
  - [Record preview](#record-preview)
  - [Resetting consumer group offsets](#resetting-consumer-group-offsets)
  - [Monitoring consumer group lag](#monitoring-consumer-group-lag)
  - [Registering and evolving schemas](#registering-and-evolving-schemas)
  - [Producing records](#producing-records)
  - [Record details](#record-details)
  - [Display settings](#display-settings)
  - [Themes](#themes)
  - [Debug logging](#debug-logging)
  - [Roadmap](#roadmap)
- [Developing ktea](#developing-ktea)
  - [Prerequisites](#prerequisites)
  - [Build from source](#build-from-source)
  - [Local dev clusters](#local-dev-clusters)
  - [Run ktea against a dev cluster](#run-ktea-against-a-dev-cluster)
  - [Run tests](#run-tests)
  - [Regenerate the demo](#regenerate-the-demo)

## Using ktea

### Installation

#### Mac

```sh
brew install ktea
```

Installed ktea from the old `jonas-grgt/ktea` tap? Switch once to keep getting updates:

```sh
brew uninstall ktea
brew untap jonas-grgt/ktea
brew install ktea
```

#### Linux

Archives and `deb`, `rpm`, `apk` and Arch Linux packages are available on the
[release page](https://github.com/jonas-grgt/ktea/releases).

#### Windows

With [WinGet](https://learn.microsoft.com/windows/package-manager/winget/):

```powershell
winget install jonas-grgt.ktea
```

With [Scoop](https://scoop.sh):

```powershell
scoop bucket add ktea https://github.com/jonas-grgt/ktea-scoop
scoop install ktea
```

Archives are also available on the [release page](https://github.com/jonas-grgt/ktea/releases).

#### Go

With Go 1.26.7 or newer:

```sh
go install github.com/jonas-grgt/ktea/cmd/ktea@latest
```

This puts `ktea` in `$(go env GOPATH)/bin`, or in `GOBIN` when that is set.

#### From source

See [Build from source](#build-from-source).

### Getting started

```sh
ktea
```

When no cluster is configured, ktea prompts you to add one. All cluster configurations, the initial one
included, can be managed through the TUI.

```
Usage:
  ktea [flags]
  ktea confluent [flags]    start by adding a Confluent Cloud cluster using the Confluent CLI
  ktea key-map              print the default keys for key-map.yaml

Flags:
  --debug        enable debug logging (see Debug logging)
  --logoless     hide the ktea logo
  --plain-fonts  disable Nerd Fonts (if you see weird icons)
  --version      print the version and exit
```

### Configuration

All configuration is stored in `~/.config/ktea/config.yaml`
(`$XDG_CONFIG_HOME/ktea/config.yaml` when `XDG_CONFIG_HOME` is set, on macOS too).
The same folder holds `key-map.yaml` ([key bindings](#key-bindings)) and `themes/` ([custom themes](#creating-your-own-theme)).

Settings changed in the TUI are saved to `config.yaml`. If you edit it by hand, restart ktea to pick up the change.

Example configuration file:

```yaml
plainFonts: true # when nerd-fonts are not available, set to true
clusters:
    - name: local
      color: '#FF0000'
      active: true
      servers:
          - localhost:9093
      sasl:
          authMethod: NONE
      tls:
          enable: true
          skipVerify: false
          caCertPath: "docker/cert/ca.crt"
      schemaRegistry:
          url: http://localhost:8081
          username: "user"
          password: "secret"
      kafkaConnectClusters:
          - name: PRD
            url: http://localhost:8083
            username: "admin"
            password: "secret"
```

The display settings (`recordsPreview`, `hideShortcuts`, `disableMouse`, `hideLogo`) and `theme` are described below.

### Schema id in a header

Newer serializers (Confluent Platform 8.1 and up) can put the schema in the `__value_schema_id` record header instead of in
front of the value: the magic byte `1` and the 16 bytes of the GUID of the schema, followed by the message indexes for
protobuf, or the magic byte `0` and the 4 bytes of the schema id. ktea reads the header for Avro and protobuf records, the
schema is fetched from the Schema Registry by its GUID. Only the header of the value is read, `__key_schema_id` is not.

### Protobuf decoding

Records serialized with the Confluent protobuf serializer (the schema id and message index in front of the message)
are decoded with the schema from the Schema Registry, like Avro records: nothing needs to be set up.
The schemas of imports are fetched from their references.

Records serialized as raw protobuf (without schema registry framing) can be decoded using your `.proto` files.
This requires [`protoc`](https://protobuf.dev/installation/) to be installed.

1. Open a record of the topic and press `d` (`details.protobuf_decoder`).
2. Browse to the directory containing the `.proto` files and press `ctrl+s`. Every directory shows how many
   `.proto` files it contains; `→`/`enter` opens a directory, `←` goes up, typing filters and directories used
   for other topics are listed first (★). All `.proto` files in the chosen directory and its subdirectories
   are compiled with `protoc`, the directory is used as import path.
3. Choose the message type of the record (press `/` to filter).
4. Optionally choose a header of the record as discriminator and adjust its value regex,
   the message type is then only used for records whose header matches.
   Choose *None* to use the message type for all other records of the topic.

Repeat these steps for every message type of the topic. Records are decoded to JSON, so searching works on the decoded values.
Pressing `d` on a topic with a decoder also allows removing it.

Without `.proto` files, choose *Without schema* in the first step (no `protoc` needed). Records are then decoded like
`protoc --decode_raw`: keys are field numbers and the types are guessed from the wire format, so varints are shown as
integers (bools, enums and `sint` look the same), fixed32/fixed64 as unsigned integers and length-delimited fields
as nested message, string or hex bytes. Such rules are stored as `raw: true` and can use a discriminator header too.

To not set up a decoder for every topic, set `protoDir` on the cluster: records of topics without a decoder, with a
header whose value is the full name of a message in that directory (e.g. `eventType: acme.orders.v1.OrderCreated`),
are decoded as that message. A directory that does not compile is ignored.

The decoders are stored per cluster in `config.yaml` and can be edited by hand as well (restart ktea afterwards):

```yaml
clusters:
    - name: local
      protobuf:
          protoc: protoc                 # optional, defaults to protoc from the PATH
          protoDir: ~/src/protos         # optional, decodes records by the message type in a header
          topics:
              - topic: orders
                protoDir: ~/src/protos
                rules:                   # the first matching rule wins
                    - messageType: acme.orders.v1.OrderCancelled
                      header: type
                      valueRegex: ^OrderCancelled$
                    - messageType: acme.orders.v1.OrderCreated   # no header: used for all other records
```


### Connecting to clusters

Multiple clusters can be added. Add one with `C-n` in the clusters tab, or upon startup when no cluster is configured.
Cluster colors are set per cluster (`color`) and do not change with the theme.

#### Authentication

Set `sasl.authMethod` (with `sasl.username` and `sasl.password` when needed) to one of:

| `authMethod`        | Meaning                    |
|---------------------|----------------------------|
| `NONE`              | no authentication          |
| `SASL_PLAINTEXT`    | SASL PLAIN                 |
| `SASL_SCRAM_SHA256` | SASL SCRAM-SHA-256         |
| `SASL_SCRAM_SHA512` | SASL SCRAM-SHA-512         |
| `SASL_OAUTHBEARER`  | SASL OAUTHBEARER           |
| `AWS_MSK_IAM`       | AWS MSK IAM                |

`SASL_OAUTHBEARER` fetches tokens from an OAuth2/OIDC provider with the client credentials grant. It is configured in
`config.yaml` only (the add/edit cluster form does not know it yet):

```yaml
sasl:
    authMethod: SASL_OAUTHBEARER
    tokenUrl: https://idp.example.com/oauth2/token
    clientId: ktea
    clientSecret: secret
    scope: kafka # optional
```

`AWS_MSK_IAM` signs with the default AWS credential chain or a named profile.
MSK IAM listeners (port 9098) require TLS, so ktea always connects over TLS for this method.
Without a `tls` block (or with `enable: false`) the broker certificate is verified against the system CAs.
`awsRegion` may be omitted when the profile or `AWS_REGION` sets a region.

```yaml
      sasl:
          authMethod: AWS_MSK_IAM
          awsRegion: eu-west-1 # optional when the profile sets a region
          awsProfile: dev # optional
      tls:
          enable: true # no caCertPath: the system CAs are used
```

#### TLS

- `tls.enable: true` enables TLS.
- `tls.skipVerify: true` skips TLS certificate verification (not recommended for production).
- `tls.caCertPath` is the path of the CA certificate to use.
- `tls.clientCert` and `tls.clientKey` are the paths of a client certificate and key, for mutual TLS.

#### Schema Registry

A cluster can have one Schema Registry under `schemaRegistry`: `url`, optional `username` and `password`
(basic auth), and an optional `tls` section with `skipVerify` and `caCertPath`.

#### Kafka Connect

A cluster can have several Kafka Connect clusters under `kafkaConnectClusters`, each with a `name`, a `url` and
optional `username` and `password` (basic auth).

#### Confluent Cloud

Confluent Cloud clusters can be added using the
[Confluent CLI](https://docs.confluent.io/confluent-cli/current/install.html), which has to be on your `PATH`:

```sh
# macOS (Homebrew)
brew install confluentinc/tap/cli

# or the install script, it installs into ./bin, move it to a directory on your PATH
curl -sL --http1.1 https://cnfl.io/cli | sh -s -- latest
mv bin/confluent /usr/local/bin/

# check it is found
confluent version
```

ktea looks for the CLI when it starts, so restart it after installing.

Adding a cluster (`C-n` in the clusters tab, or upon startup without clusters) then lets you choose between
adding it manually or from Confluent Cloud. Running `ktea confluent` starts ktea right there.
Logging in beforehand is optional, ktea offers to run `confluent login` when needed.
Use `confluent login --save` to stay logged in.

You choose the environment and Kafka cluster, then ktea creates an API key described as `ktea <date time>` and
optionally a second one for the environment's Schema Registry, and saves the cluster to `config.yaml`.
New API keys can take a minute or two to become active before you can switch to the cluster.

### Navigation and key bindings

#### Navigation

All tables can be navigated using vi like bindings next to the arrow, page and home/end keys:

- up: `k`
- down: `j`
- half page down: `d`
- half page up: `u`
- start / end: `g` / `G`

#### Key bindings

Every key can be changed in **Settings › Key Bindings**. The actions are grouped by the screen they apply to,
changed ones are marked with `●` and `/` filters them. `enter` opens a popup for the selected action:

- `a` records the next key you press as a new key, any key can be bound, `esc` and `enter` included
- `x` removes the selected key, an action without keys is unbound
- `r` restores the default keys
- `enter` saves, `esc` cancels

A key that another action of the same screen already uses is refused, the popup shows which action. Changes apply
right away and are saved to `~/.config/ktea/key-map.yaml`, which holds only the keys that differ from the defaults.
The keys of the Key Bindings page itself cannot be changed, so a binding can always be fixed there.

The file can be edited by hand too. Run `ktea key-map` to print all actions with their default keys, and copy the
lines you want to change:

```yaml
# key-map.yaml
records.copy: [c, ctrl+s]
table.page_down: [pgdown, ctrl+v]
records.toggle_preview: []
```

A list replaces the default keys, and `[]` unbinds an action. When the file is invalid, ktea starts with the
default keys and the status bar says so; the page shows why and does not save until the file is fixed, as saving
would drop what is in it. Saving from the page rewrites the file, comments written by hand are not kept.

> [!NOTE]
> The next and previous record on the record details moved from `C-n` / `C-p` to `n` / `p`, `C-p` now produces a
> record. If your key-map.yaml contains `details.prev_record: [ctrl+p]`, for example because it was copied from
> `ktea key-map`, remove that line: otherwise ktea reports a clash and starts with the default keys.

#### Mouse

ktea can be used with the mouse:

- click a tab to switch to it, click `help` to show all keys
- click a row to select it, double click it to open it as `enter` does
- scroll a table or a record with the mouse wheel

While ktea uses the mouse, the terminal does not select text on a drag. Most terminals still select text
while `shift` is held (`option` in iTerm2). The mouse can be left to the terminal in **Settings › Display**,
which saves it to `config.yaml`:

```yaml
disableMouse: true
```

### Record preview

The records page previews the payload of the selected record, on the right of the records
(from 140 columns wide) or at the bottom (from 20 lines high).

- `p` hides or shows the preview
- `P` moves it between the right and the bottom
- `c` copies the payload of the selected record, also while the preview is hidden

The choice is saved to `config.yaml`, and can also be changed in **Settings › Display**:

```yaml
recordsPreview:
    hidden: false     # true hides the preview
    position: bottom  # right (default) or bottom
```

### Searching a whole topic

The limit (**Records to scan**: 50, 500 or 5000) is the number of records read and searched, **not the number of
matches**: a search with a limit of 500 lists only the matches among 500 records. The records are divided over the
selected partitions, and when a partition has too few, the others are read further.
With the limit **Unlimited** (in the advanced search), it reads forward to the end of the selected partitions and
keeps only the matching records, at most 5000. It starts from the beginning or from a date, not from the most
recent record. The number of records scanned is shown while it reads, and `F2` stops it.

### Transformations

A transformation turns the decoded value of a record into a different JSON value with a
[jq](https://jqlang.org/manual/) filter, e.g. to pick out the fields you need. No `jq` binary is needed. It applies to
all records decoded by the same protobuf rule, or with an Avro schema of the same subject.

- On the details of a record, `e` opens the editor. The result for the shown record is displayed while you type,
  `ctrl+s` saves and `esc` cancels. Save `.` to remove the transformation.
- `t` switches between the transformed and the original value, on the records page and on the record details.
- `T` on the records page adds or removes a column with the transformed value of each record.
- Search matches the original and the transformed value.

Transformations are saved in `~/.local/share/ktea/transformations/<cluster>/<topic>.json`
(under `$XDG_DATA_HOME` when set), which keeps the last 10 filters of each; the last one applies.

Protobuf records decoded with the Schema Registry or by a message type named in a header, and Avro records that name
their schema by GUID in a header, cannot be transformed.

### Resetting consumer group offsets

On the offsets of a consumer group (**Consumer Groups**, `enter` on a group) press `C-r`. The highlighted topic is
preselected. A wizard walks through it:

1. **Check group.** Only an `Empty` consumer group can be reset. A group with members is blocked and its members are
   listed: stop its consumers and press `F5`. Static members stay until their session times out. Dead and unknown
   groups are blocked too, which includes groups using the new consumer protocol (KIP-848).
2. **Topics.** All topics the group has committed offsets for, or a selection of them.
3. **Target.** Earliest, latest, a timestamp (RFC3339), a duration ago (`15m`, `24h`, `7d`), a shift by ±N offsets,
   or, with one topic selected, a specific offset.
4. **Preview.** The current and new offset of every partition, and how many offsets are re-read or skipped. Targets
   are kept within the offsets the partition has. Partitions without a committed offset get one, except with a shift.
   `c` copies the current offsets to the clipboard.
5. **Confirm.** When offsets get skipped you have to type the group name.

Nothing is committed when the group became active or offsets moved since the preview. Afterwards every partition is
reported as applied, failed or unknown. Resetting needs the `Read` permission on the group and its topics.

> [!NOTE]
> Applications that keep their own checkpoints, such as Flink or Spark, or that use manual `assign()`, may ignore or
> overwrite the reset.

### Monitoring consumer group lag

`w` on a consumer group (**Consumer Groups**) opens a live chart of its lag: the total and a line for each of the 6
topics with the most lag. On the offsets of a group, `w` charts the lag of the highlighted topic only and `W` charts
the whole group. `t` hides or shows the total and `F5` polls right away.

The lag keeps being sampled after `esc`: reopen the chart later and the history is there. Groups and topics that are
monitored are marked with `◉`. `x` on the chart stops monitoring and drops its samples. Monitoring lasts for the
lifetime of ktea and stops when you switch clusters or quit; every cluster has its own monitors, and at most 10 run at
the same time.

Each poll costs one offset fetch of the group plus one offset request per broker leading a partition of it. Failed
polls are shown on the chart and retried with a growing interval, up to a minute.

The interval and the number of samples kept per chart can be set in `config.yaml`:

```yaml
lagMonitor:
    interval: 5s     # time between two polls (default 5s, at least 1s)
    maxPoints: 720   # samples kept per chart, older ones are dropped (default 720, 1 hour at 5s)
```

> [!NOTE]
> The lag is the end offset minus the committed offset. On compacted topics and topics written with transactions
> the offsets have gaps (commit markers, removed records), so the lag can be higher than the number of records left to
> read. Partitions without a committed offset are left out of the lag and counted separately.

### Creating a connector

`C-n` on the connectors (**Kafka Connect**) lists the installed plugins. `enter` on one opens a config to fill in with
your editor. It has the settings that are required or important and have no default. Add others as needed, what stays
`null` is left out.

Connect then checks the config, as it does when [editing one](#editing-the-config-of-a-connector). `enter` creates the
connector after you reviewed it, and ktea shows whether its tasks run. A connector with the same name is never
overwritten.

`C` on a connector **clones** it: the same steps, starting with its config and only the name to fill in. Change what the
two may not share as well, such as the topic or the file they write to. A clone has its own offsets, so it starts from
the beginning unless its config says otherwise.

### Editing the config of a connector

`e` on a connector (**Kafka Connect**), or on its config (`C-o`), opens the config as JSON in `$VISUAL`, `$EDITOR` or
else `vi`.

1. Save and close the editor. Nothing is sent when nothing changed.
2. Connect checks the config. What it refuses is listed per setting, `e` continues with the text as it was typed.
3. The **diff** is shown, `enter` applies it and `esc` discards it. Read it well: Connect does not report settings it
   does not know, such as a misspelled name.
4. Connect restarts the tasks. ktea follows them for up to 10 seconds and shows whether they run, or the stack trace
   when one failed. A config that is applied is not rolled back when its tasks fail.

The config is read again right before it is applied. If it was changed in the meantime nothing is applied, and the
diff with the new config is shown to confirm again. Values that Connect masks (`****`) have to be filled in, applying
them would replace the real password. The file is only readable by you and removed when the editor closes.

### Secrets in the config of a connector

Secrets are shown as `••••••` in a config and its diff, `s` shows them and hides them again. ktea hides every setting
that Connect reports as a `PASSWORD`, and every setting that Connect does not report at all, such as those of an Avro
converter. A password inside a setting of another type, such as the URL of a JDBC connector, is shown.

Connect reports the types when it checks the config, which ktea asks for when you open it. Some plugins connect to their
database for that, so it can take a few seconds. Until then, and when it fails, all values are hidden except the name and
class of the connector. The editor and a copy (`c`) always have the real values.

### Changing the offsets of a connector

`o` on a connector (**Kafka Connect**) shows how far it is: the offsets of a sink in its topics, or the position of a
source in the system it reads. `e` opens them as JSON in your editor, the connector keeps running meanwhile.

- Change an offset to go back or forward. Going back repeats records, going forward skips them.
- Set an `offset` to `null` to reset that partition, or all of them to start over.

The **diff** is shown first. `enter` then stops the connector, changes only the offsets that differ, and brings the
connector back in the state it had: running, paused or stopped. Every step is shown with the time that is left. When
the connector does not stop within 30 seconds nothing is changed, and it is started again. If ktea is closed half way
the connector can stay stopped, `R` in the list starts it.

Connect cannot always tell whether a source connector uses the changed offsets, what it answers is shown. Viewing
offsets and stopping connectors needs Kafka Connect 3.5, changing offsets 3.6.

### Registering and evolving schemas

`e` on the details of a subject (**Schema Registry**) opens the latest version of its schema in an editor, to register
the next version. The same preview is used for what is typed in the register page (`C-n` on the subjects), for a new
subject as well as for an existing one.

1. Edit the schema. Nothing is sent to the registry while typing. `C-s` checks it, `esc` goes back (after asking when
   the schema was changed).
2. The registry is asked whether the schema is valid and compatible with the latest version, at the compatibility
   level of the subject (or the global one). A schema that is not valid JSON, or empty, is not sent at all.
3. The preview shows the verdict, the versions (`version 3 -> 4`), the level and mode of the registry, the reasons the
   registry gives when the schema is incompatible, and the **diff** with the latest version. `j`/`k`, `pgup`/`pgdn`,
   `g` and `G` scroll the diff. Avro and JSON schemas are indented before they are compared, so only real changes
   show up, in the order their keys are written.
4. `enter` or `y` registers the schema, exactly as it was typed. `e` or `esc` returns to the editor, with the text as
   it was. `r` checks again.

Registering is not possible, and says why, when the schema is incompatible, when it is the same as the latest
version (also when only its formatting differs), and when the registry or subject is in `READONLY` or `IMPORT` mode.
There is no way to force an incompatible schema in: the registry would refuse it.

The latest version is read again right before registering. If someone else registered a version in the meantime,
nothing is registered: the preview is refreshed against the new version, and has to be confirmed again. This narrows
the window but does not close it, the registry has no conditional registration, and it enforces compatibility itself.

A registry that has no compatibility endpoint cannot verify the schema: the preview says *not verified* and registering
asks for an extra confirmation. A new subject, or one of which all versions were deleted, has nothing to be compatible
with and is shown without a diff; the registry validates the schema when it is registered. At level `NONE` any valid
schema is accepted, the preview says so.

If a request times out (15 seconds), what was typed is kept. A registration that timed out is not necessarily lost:
ktea reads the latest version to find out whether the schema was stored, and otherwise says that it may have been.
Evolving starts from the latest version only, the type of the schema is the one of the subject, and its references
are passed on as they are.

> [!NOTE]
> The reasons of an incompatibility depend on the registry: Confluent Schema Registry 6 and up gives them, other
> registries may only say that the schema is incompatible.

### Producing records

`C-p` opens the form to produce a record to a topic, on the topics page, on the records page of a topic and on
the details of a record. `esc` goes back to the page it was opened from; records keep being read in the meantime.

### Record details

`enter` opens the details of the selected record. `n` and `p` show the next and the previous record, `C-p`
produces a record to its topic and `esc` goes back to the records.

### Display settings

These can be changed in **Settings › Display**, which saves them to `config.yaml`.

#### Shortcuts footer

The bottom line of every page lists its shortcuts with the keys in use. When not all of them fit, it ends with
the help key, `F1` shows all of them. The footer is shown by default and can be hidden:

```yaml
hideShortcuts: true
```

#### Logo

The ASCII logo at the top of the screen is shown by default. Pass `--logoless` to hide it for a single run,
or hide it persistently:

```yaml
hideLogo: true
```

### Themes

ktea comes with several color themes, and you can write your own.
Choose one with the `theme` key in `~/.config/ktea/config.yaml`:

```yaml
theme: desert
```

Or open **Settings › Themes**, select a theme and press `enter`: it is applied right away and saved to `config.yaml`.
Themes you add to the themes folder show up there the next time you open the tab.
If you edit `config.yaml` by hand, restart ktea to pick up the change.

#### Built-in themes

| Theme        | Description                                                                           |
|--------------|---------------------------------------------------------------------------------------|
| `default`    | ktea's original pink and indigo colors. Used when `theme` is not set.                 |
| `dracula`    | The [Dracula](https://draculatheme.com) palette, with Alucard on light terminals.     |
| `catppuccin` | The [Catppuccin](https://catppuccin.com/palette/) palette: Mocha when dark, Latte when light. Paints the flavor's background. |
| `catppuccin-latte`, `catppuccin-frappe`, `catppuccin-macchiato`, `catppuccin-mocha` | One Catppuccin flavor, always, whatever your terminal's background. Paints the flavor's background. |
| `desert`     | Muted sand gold and sage green. Paints the whole terminal dark brown when dark.       |
| `tokyonight` | [Tokyo Night](https://github.com/folke/tokyonight.nvim): Night when dark, Day when light. |
| `tokyonight-night`, `tokyonight-storm`, `tokyonight-moon`, `tokyonight-day` | One Tokyo Night style, always. |
| `gruvbox`    | [Gruvbox](https://github.com/morhetz/gruvbox): dark or light, following the terminal. |
| `gruvbox-dark`, `gruvbox-light` | One Gruvbox mode, always. |
| `nord`       | [Nord](https://www.nordtheme.com), dark only. |
| `rose-pine`  | [Rosé Pine](https://rosepinetheme.com/palette/): Main when dark, Dawn when light. |
| `rose-pine-main`, `rose-pine-moon`, `rose-pine-dawn` | One Rosé Pine variant, always. |
| `solarized`  | [Solarized](https://ethanschoonover.com/solarized/): dark or light, following the terminal. |
| `solarized-dark`, `solarized-light` | One Solarized mode, always. |
| `onedark`    | Atom's [One Dark](https://github.com/atom/one-dark-syntax), dark only. |

All themes except `default`, `dracula` and `desert` paint their own background, and they highlight
record payloads with the matching syntax style.

Most themes have a dark and a light variant.
When ktea starts, it asks your terminal whether its background is dark or light and uses the matching variant.
Themes named after one variant, such as `catppuccin-mocha` or `gruvbox-light`, always use that variant, and so do `nord` and `onedark`.

Themes that paint the background also set the default text color, and ktea restores your terminal's own colors when you switch to another theme or quit.

#### Creating your own theme

1. Create the folder `~/.config/ktea/themes/`.
2. Add a file `<name>.yaml` to it, for example `~/.config/ktea/themes/ocean.yaml`.
3. Set `theme: ocean` in `config.yaml` (the file name without `.yaml`).
4. Start ktea.

A custom theme starts from a built-in theme (its `base`) and changes only the colors you list.
A small file is enough to tweak an existing theme:

```yaml
# ~/.config/ktea/themes/my-dracula.yaml
base: dracula
dark:
  primary: "#50fa7b"
```

The file has these keys. All of them are optional:

| Key      | Meaning                                                                                                                  |
|----------|--------------------------------------------------------------------------------------------------------------------------|
| `base`   | Built-in theme to start from. Defaults to `default`.                                                                     |
| `dark`   | Colors used on a dark terminal background.                                                                               |
| `light`  | Colors used on a light terminal background. When missing, the `dark` colors are used for light terminals too.           |
| `syntax` | [Chroma style](https://xyproto.github.io/splash/docs/) used to highlight record payloads, e.g. `monokai` or `nord`.       |

Colors are hex values (`"#ff79c6"`) or ANSI color numbers 0-255 (`"212"`).
Always put colors in quotes, because YAML treats an unquoted `#` as the start of a comment.

These colors can be set under `dark` and `light`:

| Color          | Used for                                                             |
|----------------|----------------------------------------------------------------------|
| `primary`      | active tab, table selection, highlighted counts, buttons             |
| `primaryMuted` | inactive counts and selected-but-unfocused chips                     |
| `accent`       | prompts and form titles                                              |
| `highlight`    | keys in the help screen, paused connectors and tasks |
| `text`         | regular text                                                         |
| `textMuted`    | secondary text and inactive border titles                            |
| `textFaint`    | inactive tabs and placeholders                                       |
| `onPrimary`    | text drawn on a `primary` background                                 |
| `match`        | background of the part of a record that matched a search (defaults to `highlight`) |
| `onMatch`      | text drawn on a `match` background (defaults to black or white, whichever reads better) |
| `surface`      | status bar background                                                |
| `surfaceAlt`   | inactive chips and buttons                                           |
| `borderFocus`  | border of the focused element                                        |
| `borderBlur`   | border of unfocused elements                                         |
| `active`       | active tab inside a bordered box                                     |
| `success`      | success messages, running connectors and tasks |
| `error`        | error messages, failed connectors and tasks |
| `background`   | paints the whole terminal background while ktea runs and makes `text` the default text color (leave it out to keep your terminal's colors) |

A complete theme that sets every color:

```yaml
# ~/.config/ktea/themes/ocean.yaml
syntax: nord
dark:
  primary: "#5fb3d9"
  primaryMuted: "#3d7a99"
  accent: "#7fd1b9"
  highlight: "#e6c07b"
  text: "#d8e3ea"
  textMuted: "#9fb2bf"
  textFaint: "#6b7f8c"
  onPrimary: "#0f1a21"
  surface: "#1d2b35"
  surfaceAlt: "#26394a"
  borderFocus: "#7fd1b9"
  borderBlur: "#26394a"
  active: "#5fb3d9"
  success: "#7fd1b9"
  error: "#e06c75"
  background: "#0f1a21"
light:
  primary: "#1f6f99"
  accent: "#2f8f74"
  text: "#14232d"
  onPrimary: "#ffffff"
```

The `light` section above only lists four colors. That is fine: colors you leave out come from `base`,
not from `dark`, so here they are taken from the `default` theme's light variant.

If a theme file has a mistake, such as an unknown color name, an invalid color or an unknown base,
ktea does not start and prints which field is wrong, for example:

```
ktea: theme "ocean": unknown color dark.primry
```

### Debug logging

Debug logs are written when `ktea` is started with `--debug`:

```sh
ktea --debug                 # writes ./debug.log
ktea --debug=/tmp/ktea       # writes /tmp/ktea/debug.log (when /tmp/ktea is a directory)
ktea --debug=/tmp/ktea.log   # writes /tmp/ktea.log
```

The path must be attached with `=`; `--debug /path` is not supported.

### Roadmap

- Add more authentication methods
- Add support for more message formats such as schema registry protobuf.
- Add ACL management.
- File based import/export of topics.
- Add consumption templating support.
- Many more, just file an issue requesting a feature!

## Developing ktea

### Prerequisites

- Go, at the version in [`go.mod`](go.mod)
- Docker with Compose, for the local dev clusters and the tests (they use testcontainers)
- `make` (optional, every goal below shows the command it wraps)

Run `make` to list all goals.

### Build from source

```sh
go build -o ktea ./cmd/ktea
```

Releases are built with [GoReleaser](https://goreleaser.com) from `.goreleaser.yaml`.

### Local dev clusters

A docker-compose setup is provided to quickly spin up a local Kafka cluster with pre-created topics, consumer groups,
committed offsets etc. All clusters bind port 9092, so only one runs at a time: every `up` goal stops the others first.

| Goal            | Compose file                     | What runs                                                                                                                                                  |
|-----------------|----------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `make docker-up` | `docker/docker-compose.yml`       | broker on `localhost:9092`, Schema Registry on `:8081`, Kafka Connect on `:8083` (basic auth `admin` / `secret`) and `:8084` (no auth) with datagen connectors, of which `kafka-connect-datagen-secret` has a password in its config |
| `make docker-up-ssl` | `docker/docker-compose-ssl.yml`   | a cluster only: PLAINTEXT on `9092`, SSL on `9093`, SASL_SSL on `9094` (users in `docker/cert/server-jaas.conf`), CA in `docker/cert/ca.crt`             |
| `make docker-up-scram` | `docker/docker-compose-scram.yml` | Redpanda with SASL/SCRAM-SHA-256 (`admin` / `adminadmin`) and its Schema Registry on `:8081`                                                               |
| `make docker-up-oauthbearer` | `docker/docker-compose-oauthbearer.yml` | Kafka with SASL/OAUTHBEARER on `9092` and a mock OIDC server whose token url is `http://localhost:8090/default/token` (any client id/secret, scope `kafka`) |

Other goals:

- `make create-resources` creates topics, consumer groups and offsets on the default cluster
- `make gen-data` produces test records, see below
- `make seed` does both
- `make logs` follows the logs of the running cluster
- `make docker-down` stops all clusters, `make clean` also deletes their data

The [example configuration](#configuration) connects to the `docker-up-ssl` cluster on port 9093 with the dev CA.

#### Generate data

After the local cluster is up and running, you can generate some data to work with,
using `make gen-data` (`go run ./cmd/gen-data`), or `make seed` to create the resources first. It produces records to `localhost:9092`. The suffix of a topic
tells how its records are serialized:

| Suffix   | Records                                                                                   |
|----------|-------------------------------------------------------------------------------------------|
| `.avro`  | Avro, the schemas are registered in the Schema Registry on `localhost:8081`               |
| `.avro.header` | Avro, with the schema id in the `__value_schema_id` header instead of in front of the value (Schema Registry 8.1 and up) |
| `.json`  | JSON text (`make create-resources` adds `dev.reporting.sale.json` and `dev.reporting.country.json`) |
| `.proto` | Protobuf, the `eventType` header holds the message type. The schemas of `dev.finance.payment.proto` and `dev.order.shipment.proto` are registered in the Schema Registry and their records have its framing, so ktea decodes them as is. `dev.product.stock.proto` is raw protobuf: it needs a decoder |

The `.proto` files of the protobuf topics are in `docker/proto`, `make gen-data` compiles them itself. ktea needs `protoc` (`brew install protobuf`) to decode them by name.
To decode these topics in ktea, open a record, press `d` and choose `docker/proto` and the message type
(`io.jonasg.ktea.payment.PaymentProcessed` for `dev.finance.payment.proto` and so on), or choose *Without schema*.
Most records of `dev.customer.feedback.avro` have a payload of several hundred lines, with the words
`FAILED payment`, `refund requested`, `delivery delayed` and `escalated to manager` scattered over it,
to try out scrolling and search highlighting. Run it again against a cluster filled earlier to get the new
schema version, the new records are added to the existing ones.

### Run ktea against a dev cluster

Use `make run` (`go run -tags dev ./cmd/ktea`) to run `ktea` from the root of the repository,
or `make run-debug` to also write a `debug.log`
(use `go run -tags dev ./cmd/ktea --debug=PATH` to write it somewhere else).

> Note: running the tui with the `dev` build tag simulates an artificially slow network by sleeping for 2 seconds
> when doing network IO. This way the loaders and spinners can be visually asserted.

### Run tests

Because of interfering testcontainers kafka brokers the tests, for now, can't be run in parallel.
This will be fixed in the future.

```sh
go test -count=1 ./... -p 1
```

### Regenerate the demo

The demo GIF above is generated with [VHS](https://github.com/charmbracelet/vhs). With the dev cluster up and
filled (`make docker-up && make seed`), run `make demo`. See [docs/demo](docs/demo/README.md) for details.

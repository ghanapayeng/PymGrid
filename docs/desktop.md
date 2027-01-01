# PymGrid Desktop 0.2.0

A standalone desktop window with a live cluster dashboard, three local
processing slots on supported CPUs, and native file and save dialogs.
The runtime is included. Local processing works offline without a browser,
Docker, Java installation, or an account.

## Install

Download one archive from [Releases](https://github.com/ghanapayeng/PymGrid/releases/latest)
and extract it completely. Keep the runtime and application folders together.
The SHA256SUMS.txt asset lists checksums.

- **Ubuntu** — Select x64 for Intel/AMD or arm64 for ARM. Extract the tar.gz
  and run `./PymGrid/bin/PymGrid` in the extracted folder. A graphical desktop is required.
- **Windows x64** — Extract the ZIP and open `PymGrid\PymGrid.exe`.
- **macOS** — Choose Apple Silicon for M-series Macs or Intel for older Macs.
  Unzip and open `PymGrid.app`.

Windows builds have no publisher signature and the macOS apps are ad-hoc
signed without Apple notarization. Your OS may warn or block launch.
The previous browser launcher is no longer used.

## Process files

Choose **Submit job**, select up to 100 JPEG or PNG images and enter output
dimensions. The app stretches each image to fit. Local input is limited to
40 megapixels per file and output to 16 megapixels per file. Choose a new ZIP
filename. Numbered PNGs follow the selection order. Storage lists this
session's archives. Closing the application ends the session.

## Connect a cluster

The optional Linux controller and workers are separate. Start the matching
repository version with `make start-controller` and `make workers` on the same
machine. Select **Connect** and paste the token from `.env.api-token`.
Credentials stay in process memory. Choose **Submit job** and check the
cluster option to use the controller. Staged files remain in its workspace.
Cluster results are stored in MinIO. The desktop client polls localhost every
2.5 seconds. It displays the latest 20 cluster jobs, worker assignments,
heartbeat ages and retry counts. Controller latency includes helper startup.

Drag the topology to rotate, scroll to zoom and click workers for details.
The visualization uses a projected diagram. Local slots indicate capacity,
not networked machines. Scheduler and monitoring views are read-only.
PymGrid Play opens an independently installed Moonlight client. Pairing
and streaming require an owner-approved Sunshine host and use Moonlight.

## Build from source

Use a matching JDK 21 with jpackage, Go 1.23 or later and Python 3.12.
Linux packaging tests require xvfb-run and xauth. See the desktop workflow
for platform arguments. Example for Ubuntu x64 from a fresh checkout:

```sh
python3 desktop/package.py linux amd64 PymGrid-Ubuntu-x64
```

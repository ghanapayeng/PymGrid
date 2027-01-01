# PymGrid Desktop

Batch resize JPEG and PNG images in your default browser. The app runs a local
Go server and up to three processing workers on your own computer. Local
processing requires no account, Docker, Go installation or external service.

## Start the app

- **Ubuntu** — Choose x64 for most Intel/AMD PCs or arm64 for ARM systems.
  Extract the tar.gz archive, open a terminal in the extracted folder and run
  `./PymGrid`. Requires a graphical session with xdg-open.
- **Windows** — Extract the x64 ZIP and double-click `PymGrid.exe`.
- **macOS** — Choose Apple Silicon for M-series chips or Intel for older Macs.
  Extract the ZIP and open `PymGrid.app`.

These are portable builds. Windows has no publisher signature. The Mac bundles
are ad-hoc signed and have no Apple notarization. Your operating system may
block the first launch. Check SHA256SUMS.txt against the downloaded file.
If your system requires a trusted publisher, build from source using Go
from the repository root with `go run ./cmd/desktop`.

## Resize images

1. Select or drop up to 100 JPEG or PNG files. The whole request must fit
   within 256 MiB, with up to 40 megapixels per input.
2. Choose width and height. Each side is limited to 8192 pixels, with a
   maximum output of 16 megapixels. Images stretch to the requested size.
3. Click **Resize images**, then **Save ZIP**. Numbered PNGs follow the
   input list. Originals stay in place. Large images can use substantial RAM.
4. Click **Quit app** to stop the local server before closing the browser tab.
   The private session URL is for this computer only. Relaunch for a new one.

## Optional cluster submission

Start the matching PymGrid controller and workers on the same machine
using the [repository setup](https://github.com/ghanapayeng/PymGrid#days-915--run-the-image-pipeline).
Choose **Local PymGrid cluster**, enter the controller token from
`.env.api-token` and submit. The dashboard shows the job and the cluster
stores its PNGs in MinIO. Staged inputs remain in the controller workspace,
including any successful uploads from an interrupted submission.

The full Docker cluster is a separate Linux setup. The portable downloads
include the local image application and cluster client.

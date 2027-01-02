"""PymGrid Play: run Moonlight Qt against an owner-approved Sunshine host."""
import argparse
import ipaddress
import os
import shutil
import socket
import statistics
import subprocess
import sys
import time

# Index in ascending quality order. Bitrates are in Kbps.
PROFILES = {"low": (720, 30, 5000), "balanced": (720, 60, 10000),
            "high": (1080, 60, 20000)}
LEVELS = tuple(PROFILES)


def host_address(value):
    try:
        addr = ipaddress.IPv4Address(value)
    except ValueError:
        raise argparse.ArgumentTypeError("Enter the host's private IPv4 address.") from None
    networks = ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10")
    if not any(addr in ipaddress.ip_network(net) for net in networks):
        raise argparse.ArgumentTypeError("Use a LAN or private VPN address.")
    return str(addr)


def app_name(value):
    value = value.strip()
    if not value or value.startswith("-") or not value.isprintable():
        raise argparse.ArgumentTypeError("Use the exact game name from list.")
    return value


def find_client():
    for name in ("moonlight", "moonlight-qt"):
        path = shutil.which(name)
        if path:
            return path
    if os.name == "nt":
        path = os.path.join(os.environ.get("ProgramFiles", r"C:\Program Files"),
                            "Moonlight Game Streaming", "Moonlight.exe")
        if os.path.isfile(path):
            return path
    raise FileNotFoundError("Install Moonlight Qt or specify --client PATH before the command.")


def probe(host):
    """TCP setup time on Sunshine's default HTTP port, not video latency."""
    start = time.monotonic()
    try:
        with socket.create_connection((host, 47989), timeout=0.75):
            return (time.monotonic() - start) * 1000
    except OSError:
        return None


def choose(samples):
    valid = [ms for ms in samples if ms is not None]
    if len(valid) < len(samples) - 1 or not valid:
        return 0
    median = statistics.median(valid)
    if median > 45 or max(valid) - min(valid) > 35:
        return 0
    if median > 18 or len(valid) < len(samples):
        return 1
    return 2


def stream_args(client, host, app, level):
    height, fps, rate = PROFILES[LEVELS[level]]
    return [client, "stream", host, app, f"--{height}", "--fps", str(fps),
            "--bitrate", str(rate), "--performance-overlay", "--no-quit-after"]


def stop(process):
    if process.poll() is None:
        process.terminate()
        try:
            process.wait(timeout=3)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait()


def session(client, args):
    if args.quality == "auto":
        level = choose([probe(args.host) for _ in range(5)])
    else:
        level = LEVELS.index(args.quality)

    deadline = time.monotonic() + args.minutes * 60
    while time.monotonic() < deadline:
        print(f"Starting {args.app} · {LEVELS[level]} · Ctrl+C to disconnect", flush=True)
        process = subprocess.Popen(stream_args(client, args.host, args.app, level))
        samples = []
        slow_windows = 0
        try:
            while True:
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    print("Session time limit reached. Disconnecting.")
                    return 0
                try:
                    return process.wait(timeout=min(5, remaining))
                except subprocess.TimeoutExpired:
                    pass
                if not args.adapt or not level or remaining <= 6:
                    continue
                samples.append(probe(args.host))
                if len(samples) == 5:
                    # An unreachable probe alone is not evidence of a slow stream.
                    poor = any(ms is not None for ms in samples) and choose(samples) < level
                    slow_windows = slow_windows + 1 if poor else 0
                    samples.clear()
                    if slow_windows >= 2 and time.monotonic() + 6 < deadline:
                        if process.poll() is not None:
                            return process.returncode
                        level -= 1
                        print("Sustained network delays. Reconnecting at lower quality.")
                        break
        finally:
            stop(process)
        time.sleep(3)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", help="Path to the native Moonlight Qt executable")
    commands = parser.add_subparsers(dest="action", required=True)
    for action in ("pair", "list", "start"):
        cmd = commands.add_parser(action)
        cmd.add_argument("host", type=host_address)
        if action == "start":
            cmd.add_argument("app", type=app_name)
            cmd.add_argument("--quality", choices=("auto", *LEVELS), default="auto")
            cmd.add_argument("--minutes", type=int, default=60, help="Session limit (1–240)")
            cmd.add_argument("--adapt", action="store_true",
                             help="Reconnect at lower quality after sustained delays")
    args = parser.parse_args(argv)
    if args.action == "start" and not 1 <= args.minutes <= 240:
        parser.error("--minutes must be between 1 and 240")
    try:
        client = args.client or find_client()
        if args.action == "start":
            return session(client, args)
        if args.action == "pair":
            print("Ask the host owner to approve Moonlight's PIN in Sunshine.", flush=True)
        return subprocess.run([client, args.action, args.host]).returncode
    except OSError as exc:
        print(f"PymGrid Play: {exc}", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    sys.exit(main())

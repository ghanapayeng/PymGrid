"""Build on the target OS using a JDK and Go matching the target CPU."""
from pathlib import Path
import plistlib, shutil, os, subprocess as sp, sys

def run(*args):
    sp.run(args, check=True)


target, arch, bundle = sys.argv[1:]
version = Path("docs/desktop-version").read_text().strip().removeprefix("v")
win, mac = target == "windows", target == "darwin"
dist, package, classes, app = map(Path, ("dist", "package", "build/classes", "build/input"))
for folder in [dist, package, classes, app]:
    folder.mkdir(parents=True, exist_ok=True)

run("javac", "--release", "21", "-encoding", "UTF-8", "-d", classes, *Path("desktop").glob("*.java"))
run("java", "-Djava.awt.headless=true", "-cp", classes, "Smoke")
if target == "linux":
    run("xvfb-run", "-a", "java", "-cp", classes, "Smoke", "ui")
run("jar", "--create", "--file", app / "PymGrid.jar", "--main-class", "PymGrid", "-C", classes, ".")

bridge = "bridge.exe" if win else "bridge"
env = dict(os.environ, GOOS=target, GOARCH=arch, CGO_ENABLED="0")
sp.run(
    ["go", "build", "-trimpath", "-ldflags", "-s -w", "-o", app / bridge, "./cmd/bridge"],
    env=env, check=True,
)

run("jpackage",
    "--type", "app-image", "--input", app, "--main-jar", "PymGrid.jar",
    "--main-class", "PymGrid", "--name", "PymGrid",
    "--app-version", "1.2.0" if mac else version, "--vendor", "Ghana Payeng",
    "--dest", package,
    "--add-modules", "java.desktop,jdk.charsets,jdk.localedata",
    "--java-options", "-Xmx1536m")

shutil.copy("LICENSE", package)
shutil.copy("docs/desktop.md", package)
shutil.copy(Path(sp.check_output(["go", "env", "GOROOT"], text=True).strip()) / "LICENSE", package / "GO-LICENSE.txt")

helper = next(package.rglob(bridge))
assert (helper.parent / "PymGrid.jar").exists()
if not win:
    helper.chmod(0o755)

if mac:
    info = package / "PymGrid.app/Contents/Info.plist"
    metadata = plistlib.loads(info.read_bytes())
    metadata["CFBundleShortVersionString"] = version
    info.write_bytes(plistlib.dumps(metadata))
    run("codesign", "--force", "--sign", "-", helper)
    run("codesign", "--force", "--deep", "--sign", "-", package / "PymGrid.app")
    run("codesign", "--verify", "--deep", "--strict", package / "PymGrid.app")
    run(package / "PymGrid.app/Contents/MacOS/PymGrid", "--self-test")
    run("ditto", "-c", "-k", "--sequesterRsrc", package, dist / (bundle + ".zip"))
elif win:
    run(package / "PymGrid/PymGrid.exe", "--self-test")
    shutil.make_archive(str(dist / bundle), "zip", package)
else:
    run("xvfb-run", "-a", package / "PymGrid/bin/PymGrid", "--self-test")
    run("tar", "-czf", dist / (bundle + ".tar.gz"), "-C", package, ".")

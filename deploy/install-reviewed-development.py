"""Install the event-driven receiver for the current macOS login."""
from pathlib import Path
import os
import plistlib
import shutil
import subprocess
import sys

from reviewed_development import DIRECTORY


def install():
    codex = shutil.which("codex")
    if not codex:
        raise SystemExit("需要已登录的 Codex CLI")
    label = "click.zhangyuan.reviewed-development"
    script = Path(__file__).resolve().with_name("reviewed_development.py")
    DIRECTORY.mkdir(mode=0o700, parents=True, exist_ok=True)
    os.umask(0o077)
    log = str(DIRECTORY / "receiver.log")
    paths = [str(Path(codex).parent)]
    for program in ["python3", "go", "node", "npm", "uv", "git", "docker"]:
        path = shutil.which(program)
        if path:
            paths.append(str(Path(path).parent))
    paths += ["/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"]
    config = {
        "Label": label, "ProgramArguments": [sys.executable, "-u", str(script)],
        "WorkingDirectory": str(script.parents[2]), "KeepAlive": True, "RunAtLoad": True,
        "ThrottleInterval": 15, "StandardOutPath": log, "StandardErrorPath": log,
        "EnvironmentVariables": {"PATH": ":".join(dict.fromkeys(paths))},
    }
    plist = Path.home() / "Library/LaunchAgents" / (label + ".plist")
    plist.parent.mkdir(parents=True, exist_ok=True)
    temp = plist.with_suffix(".new")
    temp.write_bytes(plistlib.dumps(config))
    temp.replace(plist)
    domain = f"gui/{os.getuid()}"
    service = domain + "/" + label
    if subprocess.run(["launchctl", "print", service], stdout=subprocess.DEVNULL,
                      stderr=subprocess.DEVNULL).returncode == 0:
        subprocess.run(["launchctl", "bootout", service], check=True)
    subprocess.run(["launchctl", "bootstrap", domain, str(plist)], check=True)


if __name__ == "__main__":
    install()

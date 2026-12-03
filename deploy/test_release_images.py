import hashlib
import os
from pathlib import Path
import subprocess
import tarfile
import sys
import tempfile
import unittest
from unittest.mock import patch

import release


class BackendReuseTest(unittest.TestCase):
    def test_plan_requires_matching_binary_mode_and_scratch_recipe(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in ("api", "content", "chat"):
                (root / name).write_text(name)
                (root / name).chmod(0o755)
            for name in ("Dockerfile.api", "Dockerfile.service"):
                (root / name).write_bytes((release.DEPLOY / name).read_bytes())

            def digest(name):
                return hashlib.sha256((root / name).read_bytes()).hexdigest()

            image = "sha256:" + "1" * 64
            inventory = "\n".join((
                f"api old {image} {digest('api')} 755 {digest('Dockerfile.api')}",
                f"content old {image} {digest('api')} 755 {digest('Dockerfile.service')}",
                f"chat old {image} {digest('chat')} 644 {digest('Dockerfile.service')}",
            ))
            self.assertEqual(release.reuse_plan(root, inventory), {"api": ("old", digest("api"), image)})
            recipe = root / "Dockerfile.api"
            recipe.write_text(recipe.read_text() + "COPY other /other\n")
            inventory = f"api old {image} {digest('api')} 755 {digest('Dockerfile.api')}"
            self.assertEqual(release.reuse_plan(root, inventory), {"api": ("old", digest("api"), "-")})

    def test_missing_remote_copy_retries_full_archive(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in ("api", "Dockerfile.api"):
                (root / name).write_bytes(b"sample")
            transferred = []

            def simulate(command, **kwargs):
                with tarfile.open(fileobj=kwargs["stdin"], mode="r:gz") as archive:
                    transferred.append(archive.getnames())
                if len(transferred) == 1:
                    raise subprocess.CalledProcessError(75, command)

            with patch.object(release, "remote", simulate):
                release.upload_stage(root, "next", ["api", "Dockerfile.api"],
                                     {"api": ("old", "a" * 64, "-")})
            self.assertEqual(transferred, [["Dockerfile.api"], ["api", "Dockerfile.api"]])

    @unittest.skipUnless(sys.platform.startswith("linux"), "requires the Linux deployment shell tools")
    def test_staging_mixed_release_retry_and_stale_source(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            local = base / "local"
            local.mkdir()
            previous = base / "releases" / "old"
            previous.mkdir(parents=True)
            for folder in (local, previous):
                for name in ("api", "content", "chat"):
                    (folder / name).write_text(name)
                    (folder / name).chmod(0o755)
                for name in ("Dockerfile.api", "Dockerfile.service", "Dockerfile.nginx"):
                    (folder / name).write_bytes((release.DEPLOY / name).read_bytes())
            (local / "chat").write_text("changed chat")
            (local / "manifest.json").write_text("{}")
            files = sorted(p.name for p in local.iterdir())
            trace = base / "docker-calls"
            docker = base / "docker"
            docker.write_text("""#!/bin/bash
if [[ $1 == inspect ]]; then
    container=${!#}
    printf 'true %s:old sha256:%064d\\n' "${container%-1}" 1
else
    echo "$*" >> "$TRACE"
fi
""")
            docker.chmod(0o755)
            env = {"PATH": f"{base}:{os.environ['PATH']}", "TRACE": str(trace)}

            def local_ssh(command, **kwargs):
                return subprocess.run(["bash", "-c", command], check=True, **kwargs)

            with patch.dict(os.environ, env), patch.object(release, "REMOTE", str(base)), patch.object(release, "remote", local_ssh):
                inventory = local_ssh(release.stage_command("inventory"), capture_output=True, text=True).stdout
                plan = release.reuse_plan(local, inventory)
                self.assertEqual(set(plan), {"api", "content"})
                release.upload_stage(local, "next", files, plan)
                staged = base / "releases/next"
                self.assertEqual(sorted(p.name for p in staged.iterdir()), files)
                for name in files:
                    self.assertEqual((local / name).read_bytes(), (staged / name).read_bytes())
                calls = trace.read_text().splitlines()
                self.assertEqual([c.split()[0] for c in calls], ["tag", "tag", "build", "build"])
                self.assertIn("SERVICE=chat", calls[2])
                release.upload_stage(local, "next", files, plan)
                self.assertEqual(calls, trace.read_text().splitlines())

                (previous / "content").write_text("changed since discovery")
                release.upload_stage(local, "fallback", files, plan)
                cold_calls = trace.read_text().splitlines()[len(calls):]
                self.assertEqual([c.split()[0] for c in cold_calls], ["build"] * 4)
                self.assertEqual((base / "releases/fallback/content").read_text(), "content")


if __name__ == "__main__":
    unittest.main()

#!/usr/bin/env python3
"""Build self-contained Dockyard installation ZIPs (no Node/Go needed at runtime)."""
import argparse, json, os, pathlib, subprocess, tempfile, zipfile
root = pathlib.Path(__file__).resolve().parents[1]
os.environ.setdefault("GOCACHE", "/tmp/dockyard-ssh-go-cache")
p = argparse.ArgumentParser()
p.add_argument('--os', choices=['linux','windows','darwin'], default='linux')
p.add_argument('--arch', choices=['amd64','arm64'], default='amd64')
a = p.parse_args()
binary = 'dockyard-ssh' + ('.exe' if a.os == 'windows' else '')
dest = root / 'dist'
dest.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory() as tmp:
    target = pathlib.Path(tmp) / binary
    env = dict(os.environ, GOOS=a.os, GOARCH=a.arch, CGO_ENABLED='0')
    subprocess.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-s -w','-o',str(target),'.'], cwd=root, env=env, check=True)
    manifest = json.loads((root / 'plugin.json').read_text())
    manifest['runtime']['command'] = binary
    archive = dest / f"{manifest['id']}-{manifest['version']}-{a.os}-{a.arch}.zip"
    with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED) as z:
        z.write(target, binary)
        z.writestr('plugin.json', json.dumps(manifest, ensure_ascii=False, indent=2))
        z.writestr('dockyard-package.json', json.dumps({'os':a.os,'arch':a.arch}))
    print(archive)

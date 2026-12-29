#!/usr/bin/env python3
"""Package a prepared SeaTrain release with the verified local Alpine userspace."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory


RECIPE = Path(__file__).resolve().parents[1] / 'Dockerfile.runtime'
R0 = 'sub2api:2.8.13-monas-bps.13'
R0_ID = 'sha256:fb5ecafe42c3346916e901879ba5b3064c16c91ab3e0d76e748e643e377e8677'
R0_LAYERS = 20
MAX_BYTES = 550_000_000
BINARIES = ('sub2api', 'carpool-release')


def sha(path):
    digest = hashlib.sha256()
    with path.open('rb') as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b''):
            digest.update(chunk)
    return digest.hexdigest()


def inspect(ref):
    return json.loads(subprocess.check_output(['docker', 'image', 'inspect', ref], timeout=30))[0]


def require_free_tag(tag):
    result = subprocess.run(['docker', 'image', 'inspect', tag], stdout=subprocess.DEVNULL,
                            stderr=subprocess.PIPE, text=True, timeout=30)
    if result.returncode == 0:
        raise ValueError('Release tag already exists: ' + tag)
    if 'no such image' not in result.stderr.lower():
        raise RuntimeError('Unable to confirm that release tag is unused')


def verify_source(provenance=None):
    source = inspect(R0)
    if (source['Id'] != R0_ID or source['Os'] != 'linux' or source['Architecture'] != 'amd64'
            or len(source['RootFS']['Layers']) != R0_LAYERS):
        raise ValueError('Local R0 source differs from the verified linux/amd64 image')
    if provenance is not None and (provenance['provenance_verified'] is not True
                                   or provenance['local_image_id'] != R0_ID
                                   or provenance['rootfs_layer_count'] != R0_LAYERS):
        raise ValueError('R0 provenance mismatch')
    return source


def stage(package, context):
    # Never send an archived Dockerfile, .dockerignore, or sibling files to Docker.
    resources = package / 'resources'
    if resources.is_symlink() or not resources.is_dir():
        raise ValueError('Expected a resources directory')
    for path in resources.rglob('*'):
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise ValueError('Resources must contain only regular files and directories')
    for name in BINARIES:
        path = package / name
        if path.is_symlink() or not path.is_file() or not path.stat().st_size:
            raise ValueError('Missing or invalid release binary: ' + name)
        shutil.copyfile(path, context / name)
    shutil.copytree(resources, context / 'resources')
    shutil.copyfile(RECIPE, context / 'Dockerfile')
    return {name: sha(context / name) for name in BINARIES}


def verify_image(image, source, labels):
    layers = image['RootFS']['Layers']
    # One clean OS layer, optional WORKDIR metadata layer and three payloads.
    if len(layers) not in (4, 5) or layers[0] in source['RootFS']['Layers']:
        raise ValueError('Expected a clean runtime without inherited application layers')
    if not 0 < image['Size'] < MAX_BYTES:
        raise ValueError('Runtime image must be below 550 MB')
    config = image['Config']
    if (image['Os'] != 'linux' or image['Architecture'] != 'amd64'
            or config['Entrypoint'] != ['/app/docker-entrypoint.sh']
            or config['Cmd'] != ['/app/sub2api'] or config['WorkingDir'] != '/app'
            or not config.get('Healthcheck') or '8080/tcp' not in config['ExposedPorts']):
        raise ValueError('Unexpected runtime configuration')
    if any(config['Labels'].get(k) != v for k, v in labels.items()):
        raise ValueError('Runtime image labels differ from the release inputs')


def probe(image_id, binaries, version):
    command = ['docker', 'run', '--rm', '--network=none', '--read-only',
               '--platform=linux/amd64', image_id]
    output = subprocess.check_output(command + ['--version'], text=True,
                                     stderr=subprocess.STDOUT, timeout=60)
    if 'Sub2API ' + version + ' ' not in output:
        raise ValueError('Embedded version differs from the release version')
    checks = """
        test "$(id -u):$(id -g)" = 1000:1000
        test "$(stat -c %u:%g /app/data)" = 1000:1000
        test "$(stat -c %a /tmp)" = 1777
        test -s /etc/ssl/certs/ca-certificates.crt
        test -f /usr/share/zoneinfo/Asia/Shanghai
        command -v wget >/dev/null
        ./carpool-release -h >/dev/null 2>&1
        pg_dump --version
        psql --version
        sha256sum sub2api carpool-release
    """
    lines = subprocess.check_output(command + ['sh', '-ec', checks], text=True, timeout=60).splitlines()
    if (len(lines) != 4 or not lines[0].startswith('pg_dump (PostgreSQL) 18.')
            or not lines[1].startswith('psql (PostgreSQL) 18.')
            or [line.split()[0] for line in lines[2:]] != [binaries[name] for name in BINARIES]):
        raise ValueError('PostgreSQL tools or packaged executable hashes failed verification')
    return lines[:2]


def check_capacity():
    # This is a guard for the installed builder only. Leave the active
    # deployment untouched if another build could consume the headroom.
    fs = os.statvfs('/')
    used = (fs.f_blocks - fs.f_bfree) * fs.f_frsize
    available = fs.f_bavail * fs.f_frsize
    margin = 1536 * 1024 * 1024
    if used < 0 or available <= 0 or (used + margin) * 100 > (used + available) * 84:
        raise RuntimeError('Not enough space for a safe build below 85% root usage')


def build_image(package, version, revision, source_sha256, tag, *, created=None,
                provenance=None, run=None):
    if not (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.-]*', version)
            and re.fullmatch(r'[0-9a-f]{40}', revision)
            and re.fullmatch(r'[0-9a-f]{64}', source_sha256)
            and re.fullmatch(r'[a-z0-9][a-z0-9._/-]*:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}', tag)):
        raise ValueError('Invalid version, full Git revision, source SHA-256 or explicit image tag')
    if RECIPE.parent == Path('/opt/sub2api2/blue-green'):
        check_capacity()
    require_free_tag(tag)
    source = verify_source(provenance)
    created = created or datetime.now(timezone.utc).isoformat()
    with TemporaryDirectory(prefix='seatrain-image-') as temp:
        context = Path(temp) / 'context'
        context.mkdir()
        binaries = stage(package, context)
        recipe_sha = sha(context / 'Dockerfile')
        iid = Path(temp) / 'image-id'
        command = ['docker', 'build', '--platform=linux/amd64', '--network=none',
                   '--pull=false', '--iidfile', str(iid)]
        for key, value in [('VERSION', version), ('REVISION', revision), ('SOURCE_SHA256', source_sha256),
                           ('BINARY_SHA256', binaries['sub2api']), ('BUILD_DATE', created)]:
            command.extend(['--build-arg', key + '=' + value])
        command.append(str(context))
        if run:
            run('image', command)
        else:
            subprocess.run(command, stdout=sys.stderr, check=True, timeout=2400)
        image = inspect(iid.read_text().strip())
    verify_source(provenance)
    verify_image(image, source, {
        'org.opencontainers.image.version': version,
        'org.opencontainers.image.revision': revision,
        'com.monas.source-sha256': source_sha256,
        'sub2api.binary.sha256': binaries['sub2api'],
        'com.monas.binary-sha256': binaries['sub2api'],
        'com.monas.runtime-r0-oci-index': R0_ID,
    })
    postgres = probe(image['Id'], binaries, version)
    if recipe_sha != sha(RECIPE):
        raise ValueError('Runtime recipe changed during build')
    require_free_tag(tag)
    subprocess.run(['docker', 'image', 'tag', image['Id'], tag], check=True, timeout=30)
    if inspect(tag)['Id'] != image['Id']:
        raise ValueError('Tagged image differs from the verified candidate')
    return {'status': 'built_pending_runtime_acceptance', 'image': tag, 'image_id': image['Id'],
            'version': version, 'revision': revision, 'source_sha256': source_sha256,
            'runtime_base_image_id': R0_ID, 'runtime_base_layers_retained': False,
            'runtime_recipe_sha256': recipe_sha, 'runtime_builder_sha256': sha(Path(__file__)),
            'image_size_bytes': image['Size'], 'layer_count': len(image['RootFS']['Layers']),
            'runtime_layer': image['RootFS']['Layers'][0], 'binaries': binaries,
            'postgres_tools': postgres, 'uid_gid': '1000:1000'}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--package-dir', type=Path, required=True)
    parser.add_argument('--version', required=True)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--source-sha256', required=True)
    parser.add_argument('--tag', required=True)
    parser.add_argument('--receipt', type=Path)
    args = parser.parse_args()
    try:
        if args.receipt and args.receipt.exists():
            raise ValueError('Receipt path already exists')
        data = build_image(args.package_dir, args.version, args.revision, args.source_sha256, args.tag)
        output = json.dumps(data, indent=2)
        if args.receipt:
            with args.receipt.open('x', encoding='utf-8') as handle:
                handle.write(output + '\n')
        print(output)
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
        parser.error(str(exc))


if __name__ == '__main__':
    main()

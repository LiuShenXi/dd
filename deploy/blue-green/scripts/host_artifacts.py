#!/usr/bin/env python3
"""Reclaim only archived SeaTrain images and rebuildable COPY cache records."""
import argparse
import fcntl
import gzip
import json
import os
import re
import subprocess
import tarfile
from pathlib import Path

import host_space as space
from host_space import require

TAG = re.compile(r'sub2api:(0\.2\.\d+-monas\.\d+)-([0-9a-f]{9})')
ID = re.compile(r'sha256:[0-9a-f]{64}')
COPY = re.compile(
    r'\[stage-2 ([345])/5\] COPY --chown=1000:1000 '
    r'(?:--chmod=0755 (sub2api|carpool-release) /app/\2|resources /app/resources)'
)


def cli(*args):
    return subprocess.check_output(args, timeout=90, text=True, stderr=subprocess.DEVNULL)


def log(**fields):
    print(json.dumps(fields, sort_keys=True), flush=True)


def cache_rows(*filters):
    raw = cli('docker', 'buildx', 'du', '--builder', 'default', '--format=json', *filters)
    return [json.loads(line) for line in raw.splitlines() if line]


def copy_stage(row):
    if not (row.get('Type') == 'regular' and row.get('Shared') is False
            and row.get('Mutable') is False and row.get('Reclaimable') is True
            and re.fullmatch('[a-z0-9]{25}', row.get('ID', ''))):
        return 0
    match = COPY.fullmatch(row.get('Description', ''))
    if not match:
        return 0
    stage = {'sub2api': 3, 'carpool-release': 4, None: 5}[match[2]]
    return stage if stage == int(match[1]) else 0


def reclaim_cache(apply):
    rows = sorted(cache_rows(), key=copy_stage, reverse=True)
    release_steps = {r['ID'] for r in rows if copy_stage(r) == 4}
    for row in rows:
        stage = copy_stage(row)
        # Other projects can also copy /app/resources. Require the parent
        # cache record for the SeaTrain carpool-release step in that case.
        if stage == 5 and not release_steps.intersection(row.get('Parents') or []):
            continue
        if not stage:
            continue
        key = row['ID']
        selected = ('--filter', 'id=' + key)
        exact = cache_rows(*selected)
        if not exact:
            continue
        require(len(exact) == 1 and exact[0]['ID'] == key, 'Cache selector is not exact')
        if copy_stage(exact[0]) != stage or exact[0].get('Description') != row.get('Description'):
            continue
        log(cache=key, size=row['Size'], apply=apply)
        if apply:
            cli('docker', 'buildx', 'prune', '--builder', 'default', *selected, '--force')


def packaging():
    # The preflight and package builders run outside of the controller lock.
    running = cli('systemctl', 'list-units', 'seatrain-*.service', '--plain',
                  '--state=activating,active', '--no-legend', '--no-pager')
    return bool(re.search(r'seatrain-[0-9a-f]{7,40}-', running)
                or any(Path('/tmp').glob('seatrain-image-*/context/Dockerfile')))


def ensure_idle():
    require(not packaging(), 'Deployment or packaging in progress')
    require(space.ROOT.resolve() == space.ROOT and not os.path.ismount(space.ROOT), 'Release root changed')
    pins = space.released_slots()
    require(pins, 'Controller transition in progress')
    return pins


def protected_images(state, config, compose):
    # stopped_processes is an immutable audit of retired processes. The live
    # predecessor, rollback and retirement records outside that list win.
    history = state['stopped_processes']
    active = {k: v for k, v in state.items() if k != 'stopped_processes'}
    references = json.dumps([active, config, compose])
    historical = {item['image_id'] for item in history if ID.fullmatch(item['image_id'])}
    return {i for i in historical if i not in references}, references


def image_candidates(pins):
    from datetime import datetime

    state = json.loads((space.PRIVATE / 'state.json').read_text())
    config = json.loads((space.PRIVATE / 'config.json').read_text())
    compose = json.loads((space.PRIVATE.parent / 'compose.json').read_text())
    retired, refs = protected_images(state, config, compose)
    containers = cli('docker', 'ps', '-aq', '--no-trunc').split()
    require(containers, 'No containers')
    used = cli('docker', 'inspect', '--format', '{{.Image}}', *containers).split()
    require(len(used) == len(containers) and all(ID.fullmatch(i) for i in used),
            'Incomplete container image inventory')
    pinned = set(pins) | set(used)

    # An aborted deployment can leave a tag, package, and even a container.
    # Only dated, successful receipts linked to a real slot or its retirement
    # history count towards the protected releases.
    published = {}
    files = {}
    for archive, _ in space.archives(space.ROOT):
        folder = archive.parent
        ref = 'sub2api:' + folder.name
        match = TAG.fullmatch(ref)
        if not match or archive.name != 'runtime.tar.gz':
            continue
        candidate = folder / 'candidate-image-id'
        receipt = folder / 'released.json'
        if not all(space.safe_file(p, space.ROOT) for p in (candidate, receipt)):
            continue
        iid = candidate.read_text().strip()
        if not ID.fullmatch(iid) or (iid not in retired and iid not in pins):
            continue
        try:
            record = json.loads(receipt.read_text())
        except ValueError:
            continue
        if not isinstance(record, dict) or not isinstance(record.get('controller'), dict):
            continue
        revision = record.get('commit')
        if (record.get('image_id') != iid or record.get('version') != match[1]
                or not isinstance(revision, str) or not re.fullmatch('[a-f0-9]{40}', revision)
                or revision[:9] != match[2] or record['controller'].get('phase') != 'active'
                or record.get('leader') is not True or record.get('previous') != 'stopped'
                or record.get('http') != 'open' or record.get('target_health') != 'healthy'):
            continue
        try:
            checked = datetime.fromisoformat(record.get('checked_utc', ''))
        except (TypeError, ValueError):
            continue
        if checked.tzinfo is None:
            continue
        published[iid] = max(checked, published.get(iid, checked))
        if revision not in refs:
            files[iid, ref] = archive

    # Preserve ties at the cutoff, independent of image listing or build order.
    if len(published) <= 3:
        return
    cutoff = sorted(published.values(), reverse=True)[2]
    pinned.update(iid for iid, checked in published.items() if checked >= cutoff)
    names = cli('docker', 'image', 'ls', '--no-trunc', '--format',
                '{{.ID}} {{.Repository}}:{{.Tag}}', 'sub2api').splitlines()
    pinned.update(line.split()[0] for line in names[:3])
    for line in names:
        iid, ref = line.split()
        match = TAG.fullmatch(ref)
        if (not match or iid not in retired or iid in pinned or (iid, ref) not in files
                or ref in refs or match[2] in pins):
            continue
        yield ref, iid, files[iid, ref]


def inspect_image(ref, iid):
    data = json.loads(cli('docker', 'image', 'inspect', ref))[0]
    require(data['Id'] == iid and data['RepoTags'] == [ref], 'Tag changed or aliased')
    labels = data['Config']['Labels']
    match = TAG.fullmatch(ref)
    revision = labels['org.opencontainers.image.revision']
    require(re.fullmatch('[0-9a-f]{40}', revision) and revision[:9] == match[2]
            and labels['org.opencontainers.image.version'] == match[1], 'Wrong revision or version')
    return labels['com.monas.binary-sha256']


def verify_package(archive, expected):
    checked = space.verify_checksums(space.ROOT, archive)
    found = {}
    with gzip.open(archive, 'rb') as source:
        with tarfile.open(fileobj=source, mode='r|') as tar:
            for member in tar:
                name = member.name.removeprefix('./')
                require(not name.startswith('/') and '..' not in Path(name).parts and
                        (member.isdir() or member.isfile()), 'Unsafe packaged file')
                if name in space.BINS:
                    require(member.isfile() and member.size > 0 and name not in found,
                            'Invalid executable in package')
                    with tar.extractfile(member) as file:
                        found[name] = space.digest(file)
        while source.read(1024 * 1024):
            pass
    require(set(found) == set(space.BINS) and found['sub2api'] == expected, 'Package identity mismatch')
    return checked


def reclaim_images(apply):
    failures = []
    for ref, iid, archive in list(image_candidates(ensure_idle())):
        try:
            expected = inspect_image(ref, iid)
            checked = verify_package(archive, expected)
            if apply:
                require((ref, iid, archive) in image_candidates(ensure_idle()), 'Image pins changed')
                require(all(space.safe_file(p, space.ROOT) and space.unchanged(p, st)
                            for p, st in checked.items()), 'Archive changed')
                require(inspect_image(ref, iid) == expected, 'Image changed')
                cli('docker', 'image', 'rm', '--no-prune', ref)
            log(image=ref, identity=iid, archive=str(archive), apply=apply)
        except (OSError, RuntimeError, ValueError, KeyError, tarfile.TarError, EOFError,
                subprocess.SubprocessError) as error:
            log(skipped=ref, reason=str(error) if isinstance(error, RuntimeError) else type(error).__name__)
            failures.append(ref)
    require(not failures, 'Some historical images could not be verified or removed')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('kind', choices=['ready', 'cache', 'images'])
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    require(os.geteuid() == 0, 'Root required')
    with (space.PRIVATE / 'state.json.lock').open('r') as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            log(skipped='controller busy')
            if args.kind == 'ready':
                raise SystemExit(1)
            return
        if args.kind == 'ready':
            if packaging() or not space.released_slots():
                log(skipped='release in progress')
                raise SystemExit(1)
            return
        ensure_idle()
        if args.kind == 'cache':
            reclaim_cache(args.apply)
        else:
            reclaim_images(args.apply)


if __name__ == '__main__':
    main()

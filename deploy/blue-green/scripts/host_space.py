#!/usr/bin/env python3
"""Clean redundant SeaTrain executables and expired New API file logs only."""
import argparse
import glob
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tarfile
import time


ROOT = Path('/opt/sub2api2/releases')
PRIVATE = ROOT.parent / 'blue-green/private'
LOGS = Path('/opt/new-api/logs')
BINS = ('sub2api', 'carpool-release')
DAY = 86400


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def digest(stream):
    result = hashlib.sha256()
    for block in iter(lambda: stream.read(1024 * 1024), b''):
        result.update(block)
    return result.hexdigest()


def identity(st):
    return st.st_dev, st.st_ino


def unchanged(path, st):
    current = path.stat()
    return (identity(current) == identity(st) and st.st_size == current.st_size
            and st.st_mtime_ns == current.st_mtime_ns and st.st_ctime_ns == current.st_ctime_ns)


def busy_files():
    used = set()
    for pattern in ('fd/*', 'exe', 'cwd'):
        for path in glob.iglob('/proc/[0-9]*/' + pattern):
            try:
                used.add(identity(os.stat(path)))
            except (FileNotFoundError, ProcessLookupError):
                continue
    return used


def released_slots():
    config = json.loads((PRIVATE / 'config.json').read_text())
    state = json.loads((PRIVATE / 'state.json').read_text())
    if (state.get('phase') != 'active' or state.get('transition') is not None
            or state.get('installed') is not True
            or not (state.get('background_activation') or {}).get('confirmed')):
        return None
    slots = config['slots']
    active = state['active_slot']
    require(len(slots) == 2 and active in slots, 'Invalid slots')
    ids = subprocess.check_output(['docker', 'ps', '-aq'], text=True).split()
    items = json.loads(subprocess.check_output(['docker', 'inspect', *ids]))
    containers = {c['Name'].lstrip('/'): c for c in items}
    for c in items:
        for mount in c['Mounts']:
            if mount.get('Source', '').startswith('/'):
                path = Path(mount['Source']).resolve()
                require(not (path.is_relative_to(ROOT) or ROOT.is_relative_to(path)),
                        'Release path in a container mount')
    pinned = set()
    for key, slot in slots.items():
        c = containers[slot['container']]
        require(c['Image'] == slot['image_id'], 'Slot image changed')
        if key == active:
            require(c['State']['Health']['Status'] == 'healthy', 'Active slot unhealthy')
        else:
            old = state['retirements'][key]
            require(old['phase'] == 'stopped' and c['State']['Status'] == 'exited'
                    and c['HostConfig']['RestartPolicy']['Name'] == 'no'
                    and old['identity']['container_id'] == c['Id']
                    and old['identity']['image_id'] == c['Image']
                    and old['identity']['started_at'] == c['State']['StartedAt'], 'Retired slot changed')
        rev = c['Config']['Labels']['org.opencontainers.image.revision']
        require(re.fullmatch('[a-f0-9]{40}', rev), 'Missing release revision')
        pinned.update((rev[:9], c['Image']))
    return pinned


def safe_file(path, base):
    if path.is_symlink() or not path.is_file() or path.resolve() != path:
        return False
    s = path.lstat()
    return s.st_nlink == 1 and s.st_dev == base.stat().st_dev and not os.path.ismount(path)


def archives(root):
    for folder in root.iterdir():
        if folder.is_symlink() or not folder.is_dir() or os.path.ismount(folder):
            continue
        for runtime in folder.glob('runtime*'):
            match = re.fullmatch(r'runtime(?:-([0-9a-f]{9,40}))?', runtime.name)
            if not match or runtime.is_symlink() or not runtime.is_dir() or os.path.ismount(runtime):
                continue
            archive = folder / ((match[1] or 'runtime') + '.tar.gz')
            if safe_file(archive, root):
                yield archive, runtime


def duplicates(root, pins, now):
    # Archive mtime survives cleanup of the extracted files. Keep the newest
    # three distinct releases even if the active and retired slots are older.
    entries = sorted(archives(root), key=lambda e: e[0].stat().st_mtime_ns, reverse=True)
    keep = list(dict.fromkeys(a.parent for a, _ in entries))[:3]
    for archive, runtime in entries:
        folder = archive.parent
        if folder in keep or now - archive.stat().st_mtime < DAY:
            continue
        candidate = folder / 'candidate-image-id'
        if candidate.exists():
            if not safe_file(candidate, root) or candidate.read_text().strip() in pins:
                continue
        if any(rev in str(runtime) for rev in pins):
            continue
        if not all(safe_file(runtime / name, root) for name in BINS):
            continue
        before = archive.stat()
        sums = {}
        manifest = folder / 'archive.sha256'
        if archive.name == 'runtime.tar.gz' and manifest.exists():
            require(safe_file(manifest, root), 'Invalid checksum file')
            with archive.open('rb') as raw:
                expected = [digest(raw), archive.name]
            require(manifest.read_text().split() == expected, 'Checksum mismatch')
        with gzip.open(archive, 'rb') as source:
            with tarfile.open(fileobj=source, mode='r|') as tf:
                for member in tf:
                    name = member.name.removeprefix('./')
                    if name not in BINS:
                        continue
                    require(name not in sums and member.isfile(), 'Ambiguous archived binary')
                    with tf.extractfile(member) as stream:
                        sums[name] = digest(stream)
            # Consume the gzip trailer too, including CRC for older releases.
            while source.read(1024 * 1024):
                pass
        require(unchanged(archive, before), 'Archive changed')
        if set(sums) != set(BINS):
            continue
        pair = []
        for name in BINS:
            path = runtime / name
            info = path.stat()
            with path.open('rb') as f:
                if digest(f) != sums[name]:
                    break
            pair.append((path, info, sums[name]))
        if len(pair) == len(BINS):
            yield archive, before, pair


def old_logs(root, now):
    for folder in (root, root / 'blue', root / 'green'):
        if not folder.is_dir() or folder.resolve() != folder or os.path.ismount(folder):
            continue
        for p in folder.iterdir():
            if not re.fullmatch(r'oneapi-[0-9]{14}\.log(?:\.[1-3](?:\.gz)?)?', p.name):
                continue
            if safe_file(p, root):
                st = p.stat()
                if now - st.st_mtime > 14 * DAY:
                    yield None, None, [(p, st, None)]


def clean(groups, root, apply):
    rows = []
    for archive, original, group in groups:
        busy = busy_files()
        if any(identity(st) in busy for _, st, _ in group):
            continue
        for path, st, sha in group:
            require(path.is_relative_to(root) and safe_file(path, root)
                    and unchanged(path, st) and stat.S_ISREG(st.st_mode), 'File changed')
            if archive:
                require(safe_file(archive, root) and unchanged(archive, original), 'Archive changed')
            size = st.st_blocks * 512 if hasattr(st, 'st_blocks') else st.st_size
            record = dict(file=str(path), bytes=size, sha256=sha, apply=apply)
            print(json.dumps(record), flush=True)
            if apply:
                path.unlink()
            rows.append(record)
    print(json.dumps(dict(root=str(root), count=len(rows), bytes=sum(r['bytes'] for r in rows), apply=apply)))


def main():
    import fcntl
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=('releases', 'logs'))
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    require(os.geteuid() == 0, 'Root is required to inspect open files')
    now = time.time()
    if args.mode == 'logs':
        clean(old_logs(LOGS, now), LOGS, args.apply)
        return
    require(ROOT.resolve() == ROOT and not os.path.ismount(ROOT), 'Unexpected release root')
    with (PRIVATE / 'state.json.lock').open('r+') as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print('Skipped during release')
            return
        pins = released_slots()
        if pins is not None:
            clean(duplicates(ROOT, pins, now), ROOT, args.apply)
        else:
            print('Skipped incomplete cutover')


if __name__ == '__main__':
    main()

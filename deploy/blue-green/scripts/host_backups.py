#!/usr/bin/env python3
"""Retain 3 recent complete SeaTrain backups and a separate seven-day recovery point."""
import argparse
import fcntl
import json
import os
import re
import time
from dataclasses import dataclass, field
from pathlib import Path

import host_space as space
from host_artifacts import ensure_idle, log
from host_space import require

DATA = ('postgres.dump', 'redis.rdb', 'data-without-logs.tar.gz')
PROOFS = ('backup.sha256', 'candidate-image-id', 'released.json')
NAME = re.compile(r'0\.2\.\d+-monas\.\d+-[0-9a-f]{9}')


@dataclass
class Snapshot:
    folder: Path
    image: str
    timestamp: float
    # Reads may update atime. stable() rechecks device, inode, size, mtime and ctime.
    files: dict = field(compare=False)
    sums: dict


def successful(folder, record, image):
    status = record.get('controller') or {}
    rev = record.get('commit', '')
    return (re.fullmatch('sha256:[0-9a-f]{64}', image) and image == record.get('image_id')
            and re.fullmatch('[0-9a-f]{40}', rev)
            and folder.name == record.get('version', '') + '-' + rev[:9]
            and record.get('previous') == 'stopped' and record.get('leader') is True
            and record.get('http') == 'open' and record.get('database_and_redis_unchanged') is True
            and status.get('phase') == 'active' and status.get('installed') is True)


def inventory(root):
    result = []
    for folder in root.iterdir():
        if not NAME.fullmatch(folder.name) or not folder.is_dir() or folder.is_symlink():
            continue
        if not any(os.path.lexists(folder / k) for k in DATA):
            continue
        if not (folder / 'released.json').is_file():
            log(protected=folder.name, reason='no successful handoff receipt')
            continue
        require(folder.resolve() == folder and not os.path.ismount(folder)
                and folder.stat().st_uid == os.geteuid() and not folder.stat().st_mode & 0o022,
                'Unsafe release directory')
        files = {}
        for name in DATA + PROOFS:
            p = folder / name
            require(space.safe_file(p, root), 'Unsafe or incomplete backup: ' + folder.name)
            st = p.stat()
            require(st.st_size > 0 and st.st_uid == os.geteuid() and not st.st_mode & 0o022,
                    'Unsafe owner, permissions or empty file: ' + folder.name)
            files[p] = st
        image = (folder / 'candidate-image-id').read_text().strip()
        record = json.loads((folder / 'released.json').read_text())
        require(successful(folder, record, image), 'Unverified release: ' + folder.name)
        sums = {}
        for line in (folder / 'backup.sha256').read_text().splitlines():
            m = re.fullmatch(r'([0-9a-f]{64}) [ *]([^/]+)', line)
            if m and m[2] in DATA:
                require(m[2] not in sums, 'Duplicate backup record')
                sums[m[2]] = m[1]
        require(set(sums) == set(DATA), 'Missing backup checksum: ' + folder.name)
        result.append(Snapshot(folder, image, max(files[folder / k].st_mtime for k in DATA), files, sums))
    return sorted(result, key=lambda r: (r.timestamp, r.folder.name), reverse=True)


def select(rows, pins, now):
    # Multiple deployments on one day are fine. Never expire the last older
    # point until there is a more recent point that is itself seven days old.
    recent = rows[:3]
    older = next((r for r in rows[3:] if r.timestamp <= now - 7 * space.DAY), None)
    if not older:
        return rows, []
    keep = [*recent, older]
    for row in rows:
        if row.image in pins and row not in keep:
            keep.append(row)
    require(len({r.image for r in keep}) >= 4, 'Need four distinct recovery points')
    return keep, [r for r in rows if r not in keep]


def verify(row):
    for name in DATA:
        with (row.folder / name).open('rb') as f:
            require(space.digest(f) == row.sums[name], 'Backup checksum mismatch: ' + row.folder.name)


def stable(root, row, busy):
    return all(space.safe_file(path, root) and space.unchanged(path, st)
               and space.identity(st) not in busy for path, st in row.files.items())


def trim(root, rows, keep, remove, apply):
    if not remove:
        log(count=0, apply=apply)
        return
    # No deletion until ALL recovery points and targets have passed.
    for row in rows:
        verify(row)
    with (space.PRIVATE / 'state.json.lock').open('r') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        pins = ensure_idle()
        require(inventory(root) == rows and select(rows, pins, time.time()) == (keep, remove),
                'Release inventory changed')
        busy = space.busy_files()
        require(all(stable(root, r, busy) for r in rows), 'Backup changed or is open')
        total = 0
        for row in remove:
            require(row not in keep and row.image not in pins, 'Protected recovery point')
            require(stable(root, row, space.busy_files()), 'Backup changed during retention')
            size = sum(row.files[row.folder / n].st_blocks * 512 for n in DATA)
            if apply:
                for name in DATA:
                    (row.folder / name).unlink()
            log(expire=row.folder.name, bytes=size, apply=apply)
            total += size
        log(count=len(remove), bytes=total, apply=apply)


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    require(os.geteuid() == 0, 'Root required')
    pins = ensure_idle()
    rows = inventory(space.ROOT)
    keep, remove = select(rows, pins, time.time())
    log(keep=[r.folder.name for r in keep], candidates=len(remove))
    trim(space.ROOT, rows, keep, remove, args.apply)


if __name__ == '__main__':
    main()

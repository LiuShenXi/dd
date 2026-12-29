import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import tarfile
import tempfile
import time
import unittest
from unittest.mock import patch

import host_space as space


class CleanupTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.now = time.time()
        for index in range(6):
            folder = self.root / str(index)
            runtime = folder / 'runtime'
            runtime.mkdir(parents=True)
            (folder / 'postgres.dump').write_bytes(b'precious')
            (folder / 'data-without-logs.tar.gz').write_bytes(b'precious')
            archive = folder / 'runtime.tar.gz'
            with tarfile.open(archive, 'w:gz') as tar:
                for name in space.BINS:
                    path = runtime / name
                    path.write_text(name)
                    tar.add(path, arcname=name)
            stamp = self.now - (index + 2) * space.DAY
            os.utime(archive, (stamp, stamp))

    def groups(self):
        return list(space.duplicates(self.root, {'never-match'}, self.now))

    def clean(self, groups, apply=True, busy=None):
        with patch.object(space, 'busy_files', return_value=busy or set()), contextlib.redirect_stdout(io.StringIO()):
            space.clean(groups, self.root, apply)

    def manifest(self, index, multi=True):
        folder = self.root / str(index)
        names = ['runtime.tar.gz']
        if multi:
            names.extend(['inputs.json', 'srcsha'])
            (folder / 'inputs.json').write_bytes(b'{}')
            (folder / 'srcsha').write_bytes(b'build input digest')
        lines = [hashlib.sha256((folder / name).read_bytes()).hexdigest() + '  ' + name
                 for name in names]
        manifest = folder / 'archive.sha256'
        manifest.write_text('\n'.join(lines) + '\n')
        return manifest, lines

    def test_keep_three_and_all_backups(self):
        self.clean(self.groups(), apply=False)
        self.assertEqual(len(list(self.root.glob('*/runtime/sub2api'))), 6)
        self.clean(self.groups())
        self.assertEqual(self.groups(), [])
        for i in range(6):
            d = self.root / str(i)
            self.assertEqual((d / 'postgres.dump').read_bytes(), b'precious')
            self.assertEqual((d / 'data-without-logs.tar.gz').read_bytes(), b'precious')
            self.assertTrue((d / 'runtime.tar.gz').exists())
            for name in space.BINS:
                self.assertEqual((d / 'runtime' / name).exists(), i < 3)

    def test_skip_mismatch_pin_and_busy_pair(self):
        (self.root / '3/runtime/sub2api').write_text('new')
        (self.root / '4/candidate-image-id').write_text('never-match')
        busy = space.identity((self.root / '5/runtime/carpool-release').stat())
        self.clean(self.groups(), busy={busy})
        self.assertEqual(len(list(self.root.glob('*/runtime/sub2api'))), 6)

    def test_changed_archive_aborts(self):
        groups = self.groups()
        groups[0][0].write_bytes(b'invalid')
        with self.assertRaises(RuntimeError), contextlib.redirect_stderr(io.StringIO()):
            self.clean(groups)
        self.assertTrue((self.root / '3/runtime/sub2api').exists())
        self.assertFalse((self.root / '4/runtime/sub2api').exists())

    def test_valid_single_and_multi_file_checksums(self):
        self.manifest(3, multi=False)
        self.manifest(4)
        manifest, lines = self.manifest(5)
        manifest.write_text('\n'.join(line.replace('  ', ' *') for line in reversed(lines)))
        self.clean(self.groups())
        for idx in (3, 4, 5):
            folder = self.root / str(idx)
            self.assertFalse((folder / 'runtime/sub2api').exists())
            self.assertTrue((folder / 'archive.sha256').exists())
            self.assertTrue((folder / 'runtime.tar.gz').exists())
            if idx != 3:
                self.assertTrue((folder / 'inputs.json').exists())
                self.assertTrue((folder / 'srcsha').exists())

    def test_reject_malformed_duplicate_missing_or_unsafe_entries(self):
        manifest, lines = self.manifest(3)
        for invalid in ([], ['bad  runtime.tar.gz'], lines[1:], lines[:-1],
                        lines + [lines[0]], [lines[0].replace('  ', ' ')],
                        [lines[0].replace('runtime.tar.gz', '../3/runtime.tar.gz')],
                        [lines[0].replace('runtime.tar.gz', str(manifest.parent / 'runtime.tar.gz'))],
                        lines + ['0' * 64 + '  postgres.dump']):
            with self.subTest(lines=invalid):
                manifest.write_text('\n'.join(invalid))
                with self.assertRaises(RuntimeError), contextlib.redirect_stderr(io.StringIO()):
                    self.groups()
        for name in ('inputs.json', 'srcsha', 'runtime.tar.gz'):
            with self.subTest(name=name):
                manifest.write_text('\n'.join('0' * 64 + line[64:] if line.endswith(name) else line
                                              for line in lines))
                with self.assertRaises(RuntimeError), contextlib.redirect_stderr(io.StringIO()):
                    self.groups()

    def test_reject_missing_and_linked_checksum_files(self):
        manifest, _ = self.manifest(3)
        target = manifest.parent / 'inputs.json'
        original = manifest.parent / 'original'
        target.rename(original)
        for kind in ('missing', 'symlink', 'hardlink', 'dangling_manifest'):
            with self.subTest(kind=kind):
                target.unlink(missing_ok=True)
                if kind == 'symlink':
                    target.symlink_to(original)
                elif kind == 'hardlink':
                    os.link(original, target)
                elif kind == 'dangling_manifest':
                    manifest.unlink()
                    manifest.symlink_to('missing')
                with self.assertRaises(RuntimeError), contextlib.redirect_stderr(io.StringIO()):
                    self.groups()

    def test_bad_releases_do_not_block_other_verified_pairs(self):
        self.manifest(3)
        (self.root / '3/srcsha').write_text('tampered')
        bad = self.root / '4/runtime.tar.gz'
        bad.write_bytes(b'not a gzip archive')
        stamp = self.now - 6 * space.DAY
        os.utime(bad, (stamp, stamp))
        self.manifest(5)
        with contextlib.redirect_stderr(io.StringIO()) as errors, self.assertRaises(RuntimeError):
            self.clean(space.duplicates(self.root, set(), self.now))
        reports = [json.loads(line) for line in errors.getvalue().splitlines()]
        self.assertEqual([Path(row['archive']).parent.name for row in reports], ['3', '4'])
        for idx in range(6):
            for name in space.BINS:
                self.assertEqual((self.root / str(idx) / 'runtime' / name).exists(), idx != 5)

    def test_changed_manifest_input_preserves_both_files(self):
        self.manifest(3)
        groups = self.groups()
        (self.root / '3/inputs.json').write_text('changed')
        with self.assertRaises(RuntimeError), contextlib.redirect_stderr(io.StringIO()):
            self.clean(groups)
        for name in space.BINS:
            self.assertTrue((self.root / '3/runtime' / name).exists())

    def test_age_threshold_preserved_even_outside_newest_three(self):
        self.manifest(3)
        for idx in range(4):
            stamp = self.now - (idx + 1) * 3600
            os.utime(self.root / str(idx) / 'runtime.tar.gz', (stamp, stamp))
        self.clean(self.groups())
        self.assertTrue((self.root / '3/runtime/sub2api').exists())
        self.assertFalse((self.root / '4/runtime/sub2api').exists())

    def test_pressure_check_reuses_release_lock_and_ordinary_protections(self):
        (self.root / 'state.json.lock').touch()
        for used, expected in [(74, False), (75, True), (76, True)]:
            with self.subTest(used=used), patch('disk_alert.root_percent', return_value=used), \
                    patch('sys.argv', ['host_space.py', 'releases', '--min-used-percent', '75']), \
                    patch.object(space, 'ROOT', self.root), patch.object(space, 'PRIVATE', self.root), \
                    patch.object(space.os, 'geteuid', return_value=0), \
                    patch.object(space, 'released_slots', return_value=set()) as slots, \
                    contextlib.redirect_stdout(io.StringIO()) as output:
                space.main()
                self.assertEqual(slots.called, expected)
                if expected:
                    self.assertEqual(json.loads(output.getvalue().splitlines()[-1])['count'], 6)
                self.assertEqual(len(list(self.root.glob('*/runtime/sub2api'))), 6)

    def test_pressure_check_rejects_invalid_threshold_and_log_mode(self):
        for mode, percent in [('releases', '0'), ('releases', '101'), ('logs', '75')]:
            argv = ['host_space.py', mode, '--min-used-percent', percent, '--apply']
            with patch('sys.argv', argv), contextlib.redirect_stderr(io.StringIO()), \
                    self.assertRaises(SystemExit) as err:
                space.main()
            self.assertEqual(err.exception.code, 2)

    def test_logs_names_age_and_no_open_files(self):
        files = ['oneapi-20261201110000.log', 'oneapi-20261201120000.log.1.gz',
                 'other.log', 'oneapi-20261201123000.log']
        for name in files:
            f = self.root / name
            f.write_text(name)
            if name != files[-1]:
                ts = self.now - 15 * space.DAY
                os.utime(f, (ts, ts))
        self.clean(space.old_logs(self.root, self.now),
                   busy={space.identity((self.root / files[0]).stat())})
        self.assertEqual([f for f in files if not (self.root / f).exists()], [files[1]])


if __name__ == '__main__':
    unittest.main()

import contextlib
import io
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
        with self.assertRaises(RuntimeError):
            self.clean(groups)

    def test_invalid_manifest_aborts(self):
        (self.root / '3/archive.sha256').write_text('bad  runtime.tar.gz')
        with self.assertRaises(RuntimeError):
            self.groups()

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

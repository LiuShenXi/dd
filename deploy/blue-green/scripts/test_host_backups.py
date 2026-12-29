import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import tempfile
import time
import unittest
from unittest.mock import patch

import host_backups as b


class Retention(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.now = time.time()
        (self.root / 'state.json.lock').touch()
        for ctx in (patch.object(b.space, 'PRIVATE', self.root),
                    patch.object(b, 'ensure_idle', return_value=set()),
                    patch.object(b.space, 'busy_files', return_value=set()),
                    contextlib.redirect_stdout(io.StringIO())):
            ctx.__enter__()
            self.addCleanup(ctx.__exit__, None, None, None)
        for i, days in enumerate([0, .1, .2, .3, 4, 8, 12]):
            rev = str(i) * 40
            version = '0.2.32-monas.' + str(i)
            p = self.root / (version + '-' + rev[:9])
            p.mkdir(mode=0o700)
            pin = 'sha256:' + str(i) * 64
            info = dict(image_id=pin, version=version, commit=rev, previous='stopped',
                        leader=True, http='open', database_and_redis_unchanged=True,
                        controller=dict(installed=True, phase='active'))
            (p / 'candidate-image-id').write_text(pin)
            (p / 'released.json').write_text(json.dumps(info))
            (p / 'runtime.tar.gz').write_text('package')
            lines = []
            for file in b.DATA:
                data = (file + rev).encode()
                (p / file).write_bytes(data)
                os.utime(p / file, (self.now - days * 86400,) * 2)
                lines.append(hashlib.sha256(data).hexdigest() + '  ' + file)
            (p / 'backup.sha256').write_text('\n'.join(lines))
        self.rows = b.inventory(self.root)
        self.keep, self.remove = b.select(self.rows, set(), self.now)

    def trim(self, apply=True):
        b.trim(self.root, self.rows, self.keep, self.remove, apply)

    def test_keep_four_and_never_touch_program_or_receipt(self):
        self.assertEqual(self.keep, self.rows[:3] + [self.rows[5]])
        self.trim(False)
        self.assertEqual(b.inventory(self.root), self.rows)
        self.trim()
        self.assertEqual(b.inventory(self.root), self.keep)
        for r in self.rows:
            for name in (*b.PROOFS, 'runtime.tar.gz'):
                self.assertTrue((r.folder / name).is_file())

    def test_no_week_old_point_no_deletion(self):
        self.assertFalse(b.select(self.rows[:5], set(), self.now)[1])

    def test_guard_pins_and_later_cutoff(self):
        keep, _ = b.select(self.rows, {self.rows[6].image}, self.now + b.space.DAY * 4)
        self.assertEqual(keep, self.rows[:3] + [self.rows[4], self.rows[6]])

    def test_no_handoff(self):
        (self.rows[4].folder / 'released.json').unlink()
        self.assertEqual(len(b.inventory(self.root)), 6)
        with self.assertRaises(RuntimeError):
            self.trim()

    def test_pin_change_and_lock(self):
        with patch.object(b, 'ensure_idle', return_value={self.rows[4].image}):
            with self.assertRaises(RuntimeError):
                self.trim()
        self.assertEqual(b.inventory(self.root), self.rows)

    def test_bad_checksum_refuses_whole_plan(self):
        (self.keep[0].folder / 'redis.rdb').write_bytes(b'bad')
        with self.assertRaises(RuntimeError):
            self.trim()
        self.assertEqual(len(b.inventory(self.root)), 7)

    def test_reject_symlink(self):
        f = self.rows[3].folder / 'postgres.dump'
        f.unlink()
        f.symlink_to(self.rows[2].folder / 'postgres.dump')
        with self.assertRaises(RuntimeError):
            b.inventory(self.root)

    def test_busy_file(self):
        key = b.space.identity((self.rows[3].folder / 'postgres.dump').stat())
        with patch.object(b.space, 'busy_files', return_value={key}):
            with self.assertRaises(RuntimeError):
                self.trim()
        self.assertEqual(len(b.inventory(self.root)), 7)


if __name__ == '__main__':
    unittest.main()

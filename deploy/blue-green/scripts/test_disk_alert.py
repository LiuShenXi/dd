"""Exercise disk thresholds and the journal/psql boundary without Docker."""
from contextlib import redirect_stdout, redirect_stderr
import io
import subprocess
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import disk_alert as monitor


class DiskAlertTests(unittest.TestCase):
    def test_df_rounding_and_reserved_blocks(self):
        fs = SimpleNamespace(f_blocks=1100, f_bfree=309, f_bavail=209)
        with patch.object(monitor.os, 'statvfs', create=True, return_value=fs) as stat:
            self.assertEqual(monitor.root_percent(), 80)  # ceil(791 / 1000 * 100)
            stat.assert_called_once_with('/')
            fs.f_bavail = 0
            self.assertEqual(monitor.root_percent(), 100)

    def test_thresholds(self):
        for value, level, threshold in [(0, 'OK', 0), (79, 'OK', 0), (80, 'P1', 80),
                                        (84, 'P1', 80), (85, 'P0', 85), (100, 'P0', 85)]:
            with self.subTest(value=value):
                self.assertEqual(monitor.classify(value), (level, threshold))
        for invalid in (-1, True, '90', 79.9):
            with self.assertRaises(ValueError):
                monitor.event_sql(invalid)

    def invoke(self, percent, response, args=('--apply',)):
        out = io.StringIO()
        with patch.object(monitor, 'root_percent', return_value=percent), \
             patch.object(subprocess, 'run') as run, redirect_stdout(out):
            if isinstance(response, Exception):
                run.side_effect = response
            else:
                run.return_value.stdout = response
            code = monitor.main(args)
        return code, out.getvalue(), run

    def test_default_is_local_and_thresholds_cannot_be_overridden(self):
        code, log, run = self.invoke(98, '', ())
        self.assertEqual(code, 0)
        self.assertIn('used=98% level=P0 dry-run', log)
        run.assert_not_called()
        with redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            monitor.main(['--apply', '--percent', '98'])

    def test_journal_priorities_on_transitions_and_recovery(self):
        for value, action, priority in [(80, 'firing', 4), (85, 'firing', 2),
                                         (84, 'firing', 4), (79, 'resolved', 5)]:
            with self.subTest(value=value):
                code, log, run = self.invoke(value, f'\n{action}\n')
                self.assertEqual(code, 0)
                self.assertTrue(log.startswith(f'<{priority}>disk_alert mount=/'))
                self.assertIn('action=' + action, log)
                self.assertEqual(run.call_args.args, (monitor.PSQL,))
                self.assertEqual(run.call_args.kwargs['input'], monitor.event_sql(value))
                self.assertTrue(run.call_args.kwargs['check'])

    def test_steady_is_quiet(self):
        for value in (72, 86, 92):
            code, log, _ = self.invoke(value, 'steady\n')
            self.assertEqual((code, log), (0, ''))

    def test_database_error_cannot_suppress_critical_journal_or_leak_diagnostics(self):
        for result in (OSError('internal'), subprocess.TimeoutExpired('internal', 15),
                       subprocess.CalledProcessError(1, 'internal'), 'internal'):
            code, log, _ = self.invoke(95, result)
            self.assertEqual(code, 1)
            self.assertTrue(log.startswith('<2>disk_alert mount=/ used=95% level=P0'))
            self.assertNotIn('internal', log)

    def test_invalid_sample_cannot_resolve_an_alert(self):
        fs = SimpleNamespace(f_blocks=0, f_bfree=0, f_bavail=0)
        with patch.object(monitor.os, 'statvfs', create=True, return_value=fs), \
             patch.object(subprocess, 'run') as run, redirect_stdout(io.StringIO()):
            self.assertEqual(monitor.main(['--apply']), 1)
            run.assert_not_called()


if __name__ == '__main__':
    unittest.main()

import json
from pathlib import Path
from subprocess import CompletedProcess
from tempfile import TemporaryDirectory
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import runtime_image as runtime


class RuntimeImageTests(unittest.TestCase):
    def setUp(self):
        self.source = {'Id': runtime.R0_ID, 'Os': 'linux', 'Architecture': 'amd64',
                       'RootFS': {'Layers': ['r0-' + str(i) for i in range(20)]}}
        self.image = {'Id': 'candidate-id', 'Size': 320_000_000,
                      'Os': 'linux', 'Architecture': 'amd64',
                      'RootFS': {'Layers': ['os', 'server', 'cli', 'resources']},
                      'Config': {'Entrypoint': ['/app/docker-entrypoint.sh'], 'Cmd': ['/app/sub2api'],
                                 'WorkingDir': '/app', 'ExposedPorts': {'8080/tcp': {}},
                                 'Healthcheck': {'Test': ['CMD-SHELL', 'wget']}, 'Labels': {}}}

    def test_host_build_budget_excludes_reserved_blocks(self):
        fs = SimpleNamespace(f_blocks=105, f_bfree=23, f_bavail=18, f_frsize=2**30)
        with patch.object(runtime.os, 'statvfs', return_value=fs, create=True):
            runtime.check_capacity()
            fs.f_bfree, fs.f_bavail = 22, 17
            with self.assertRaisesRegex(RuntimeError, '85%'):
                runtime.check_capacity()

    def test_recipe_copies_only_userspace_and_entrypoint(self):
        recipe = runtime.RECIPE.read_text()
        lines = recipe.splitlines()
        self.assertEqual([line for line in lines if line.startswith('FROM ')],
                         ['FROM ' + runtime.R0 + ' AS r0', 'FROM scratch AS runtime', 'FROM scratch'])
        self.assertEqual([line for line in lines if line.startswith('COPY --from=r0')],
                         ['COPY --from=r0 /{0} /{0}'.format(name) for name in
                          ('bin', 'etc', 'lib', 'sbin', 'usr', 'var', 'app/docker-entrypoint.sh')])
        self.assertNotIn('RUNTIME_BASE', recipe)
        for value in ('SUB2API_NO_SUPERVISOR=1', 'RELEASE_DRAIN_START_HELD=false',
                      'GATEWAY_CONCURRENCY_STARTUP_CLEANUP_MODE=preserve',
                      'GATEWAY_BACKGROUND_JOB_MODE=coordinated', 'GATEWAY_BACKGROUND_JOBS_START_HELD=true',
                      'SUBSCRIPTION_QUOTA_ISSUE_ENABLED=false', 'SUBSCRIPTION_QUOTA_ADMISSION_ENABLED=false',
                      'SUBSCRIPTION_QUOTA_RECOVERY_ENABLED=true', 'DEFAULT_CLAUDE_SUBSCRIPTION_CONCURRENCY=3',
                      'http://localhost:${SERVER_PORT:-8080}/health'):
            self.assertIn(value, recipe)

    def test_pinned_host_source_and_checked_in_provenance(self):
        path = runtime.RECIPE.parents[2] / 'validation/claude-weekly-quota/office-r0-provenance.json'
        provenance = json.loads(path.read_text())
        with patch.object(runtime, 'inspect', return_value=self.source) as inspect:
            runtime.verify_source(provenance)
            inspect.assert_called_once_with(runtime.R0)
            with self.assertRaises(ValueError):
                runtime.verify_source(dict(provenance, provenance_verified=False))
            for override in ({'Id': 'last-release'}, {'Architecture': 'arm64'},
                             {'Os': 'windows'}, {'RootFS': {'Layers': ['other']}}):
                inspect.return_value = dict(self.source, **override)
                with self.subTest(override=override), self.assertRaises(ValueError):
                    runtime.verify_source()

    def test_size_and_ancestry_fail_closed(self):
        runtime.verify_image(self.image, self.source, {})
        for bad in ({'Size': 550_000_000}, {'Size': 0}, {'RootFS': self.source['RootFS']},
                    {'RootFS': {'Layers': ['r0-0', 'a', 'b', 'c']}}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                runtime.verify_image(dict(self.image, **bad), self.source, {})
        with self.assertRaises(ValueError):
            runtime.verify_image(self.image, self.source, {'com.monas.binary-sha256': 'missing'})

    def test_existing_tag_and_docker_failure_both_block_build(self):
        for code, error, expected in [(0, '', ValueError), (1, 'daemon unavailable', RuntimeError)]:
            with patch.object(runtime.subprocess, 'run', return_value=CompletedProcess([], code, stderr=error)):
                with self.assertRaises(expected):
                    runtime.require_free_tag('sub2api:new')

    def test_package_uses_only_allowed_inputs_and_tags_after_probes(self):
        with TemporaryDirectory() as temp:
            package = Path(temp)
            (package / 'Dockerfile').write_text('FROM previous-release')
            (package / '.dockerignore').write_text('*')
            (package / 'resources').mkdir()
            (package / 'resources/model.json').write_text('{}')
            for name in runtime.BINARIES:
                (package / name).write_bytes(name.encode())
            server, cli = [runtime.sha(package / name) for name in runtime.BINARIES]
            self.image['Config']['Labels'] = {
                'org.opencontainers.image.version': '1.0', 'org.opencontainers.image.revision': 'a' * 40,
                'com.monas.source-sha256': 'b' * 64, 'com.monas.runtime-r0-oci-index': runtime.R0_ID,
                'sub2api.binary.sha256': server, 'com.monas.binary-sha256': server,
            }

            def build(name, command):
                self.assertEqual(name, 'image')
                self.assertIn('--network=none', command)
                self.assertNotIn('-t', command)
                context = Path(command[-1])
                self.assertEqual(set(p.name for p in context.iterdir()),
                                 {'sub2api', 'carpool-release', 'resources', 'Dockerfile'})
                self.assertEqual((context / 'Dockerfile').read_bytes(), runtime.RECIPE.read_bytes())
                Path(command[command.index('--iidfile') + 1]).write_text(self.image['Id'])

            args = package, '1.0', 'a' * 40, 'b' * 64, 'sub2api:new'
            missing = CompletedProcess([], 1, stderr='Error response from daemon: No such image: sub2api:new')
            with patch.object(runtime, 'inspect', side_effect=lambda ref: self.source if ref == runtime.R0 else self.image), \
                    patch.object(runtime.subprocess, 'run', return_value=missing) as run, \
                    patch.object(runtime.subprocess, 'check_output') as probe:
                probe.side_effect = ['Sub2API 1.0 (commit: abc)', 'pg_dump (PostgreSQL) 18.2\n'
                                     f'psql (PostgreSQL) 18.2\n{server}  sub2api\n{cli}  carpool-release\n']
                data = runtime.build_image(*args, run=build)
                self.assertEqual(data['image_id'], self.image['Id'])
                self.assertFalse(data['runtime_base_layers_retained'])
                self.assertEqual(run.call_args.args[0], ['docker', 'image', 'tag', self.image['Id'], args[-1]])
                for call in probe.call_args_list:
                    self.assertIn('--network=none', call.args[0])
                    self.assertIn('--read-only', call.args[0])
                    self.assertFalse(any(option.startswith(('--entrypoint', '--user')) for option in call.args[0]))
                for responses in (['Sub2API old (commit: abc)'], ['Sub2API 1.0 (commit: abc)', 'invalid']):
                    run.reset_mock()
                    probe.side_effect = responses
                    with self.assertRaises(ValueError):
                        runtime.build_image(*args, run=build)
                    self.assertEqual(run.call_count, 1)
                    self.assertIn('inspect', run.call_args.args[0])


if __name__ == '__main__':
    unittest.main()

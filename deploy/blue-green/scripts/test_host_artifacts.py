import hashlib
import io
import json
import os
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import call, patch

import host_artifacts as artifacts


def cache_row(stage=3):
    name = {3: 'sub2api', 4: 'carpool-release', 5: 'resources'}[stage]
    mode = '--chmod=0755 ' if stage != 5 else ''
    return dict(ID=str(stage) * 25, Type='regular', Size='1MB', Parents=[str(stage - 1) * 25],
                Shared=False, Mutable=False, Reclaimable=True,
                Description=f'[stage-2 {stage}/5] COPY --chown=1000:1000 {mode}{name} /app/{name}')


class CacheTests(unittest.TestCase):
    def test_only_exact_runtime_copy_steps(self):
        for stage in (3, 4, 5):
            self.assertEqual(artifacts.copy_stage(cache_row(stage)), stage)
        row = cache_row()
        description = row['Description']
        for change in (
            dict(Type='source.local'), dict(Shared=True), dict(Mutable=True),
            dict(Reclaimable=False), dict(Reclaimable=1), dict(Shared=None),
            dict(ID='too-short'), dict(ID='a' * 24 + '*'),
            dict(Description=description.replace('3/5', '4/5')),
            dict(Description=description.replace('1000:1000', '0:0')),
            dict(Description=description.replace('/app/sub2api', '/app/carpool-release')),
            dict(Description=description + ' extra'), dict(Description='COPY . /app'),
        ):
            with self.subTest(change=change):
                self.assertEqual(artifacts.copy_stage({**row, **change}), 0)

    @patch.object(artifacts, 'cli')
    def test_generic_resources_step_is_insufficient(self, cli):
        cli.return_value = json.dumps(cache_row(5))
        artifacts.reclaim_cache(True)
        self.assertEqual(cli.call_count, 1)

    @patch.object(artifacts, 'log')
    @patch.object(artifacts, 'cli')
    def test_recheck_each_exact_id_and_never_prune_in_preview(self, cli, log):
        du = ('docker', 'buildx', 'du', '--builder', 'default', '--format=json')
        rows = [cache_row(n) for n in (3, 4, 5)]
        listing = '\n'.join(map(json.dumps, rows + [dict(cache_row(), Shared=True)]))
        for apply in (False, True):
            cli.reset_mock()
            responses, expected = [listing], [call(*du)]
            for row in reversed(rows):
                selector = ('--filter', 'id=' + row['ID'])
                responses.append(json.dumps(row))
                expected.append(call(*du, *selector))
                if apply:
                    responses.append('')
                    expected.append(call('docker', 'buildx', 'prune', '--builder', 'default',
                                         *selector, '--force'))
            cli.side_effect = responses
            artifacts.reclaim_cache(apply)
            self.assertEqual(cli.call_args_list, expected)

    @patch.object(artifacts, 'cli')
    @patch.object(artifacts, 'cache_rows')
    def test_cache_drift_or_broad_selector_never_prunes(self, rows, cli):
        for changed in ([], [dict(cache_row(), Shared=True)], [dict(cache_row(), Mutable=True)],
                        [dict(cache_row(), Reclaimable=False)]):
            rows.side_effect = [[cache_row()], changed]
            artifacts.reclaim_cache(True)
        for wrong in ([cache_row(4)], [cache_row(), cache_row(4)]):
            rows.side_effect = [[cache_row()], wrong]
            with self.assertRaises(RuntimeError):
                artifacts.reclaim_cache(True)
        cli.assert_not_called()


class ImageTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.private = self.root / 'controller/private'
        self.private.mkdir(parents=True)
        self.releases = self.root / 'releases'
        self.releases.mkdir()
        for module, name, value in ((artifacts.space, 'ROOT', self.releases),
                                    (artifacts.space, 'PRIVATE', self.private)):
            mock = patch.object(module, name, value)
            mock.start()
            self.addCleanup(mock.stop)
        self.cli = self.patched('cli')
        self.log = self.patched('log')
        self.ref = 'sub2api:0.2.32-monas.5-123456789'
        self.iid = 'sha256:' + '1' * 64
        self.archive = self.releases / self.ref.split(':')[1] / 'runtime.tar.gz'
        self.archive.parent.mkdir()
        self.expected = hashlib.sha256(b'sub2api').hexdigest()

    def patched(self, name):
        mock = patch.object(artifacts, name)
        self.addCleanup(mock.stop)
        return mock.start()

    def package(self, members=artifacts.space.BINS):
        with tarfile.open(self.archive, 'w:gz') as tar:
            for name in members:
                content = name.encode()
                member = tarfile.TarInfo('./' + name)
                member.size = len(content)
                tar.addfile(member, io.BytesIO(content))
        digest = hashlib.sha256(self.archive.read_bytes()).hexdigest()
        self.archive.with_name('archive.sha256').write_text(digest + '  runtime.tar.gz\n')

    def test_only_retired_unreferenced_ids(self):
        retired, live, old, base, config, compose = ['sha256:' + c * 64 for c in '123456']
        state = dict(stopped_processes=[dict(image_id=i) for i in
                                       (retired, live, old, base, config, compose, 'invalid')],
                     cutover=dict(target_identity=dict(image_id=live)),
                     retirements=dict(blue=dict(identity=dict(image_id=old))),
                     initial_identity=dict(image_id=base))
        allowed, refs = artifacts.protected_images(
            state, {'slots': [{'image_id': config}]}, {'services': {'green': {'image': compose}}})
        self.assertEqual(allowed, {retired})
        self.assertNotIn(retired, refs)
        self.assertIn(base, refs)

    def release(self, n):
        iid = f'sha256:{n:064x}'
        version = f'0.2.32-monas.{n}'
        revision = f'{n:09x}' + 'f' * 31
        tag = version + '-' + revision[:9]
        folder = self.releases / tag
        (folder / 'runtime').mkdir(parents=True)
        archive = folder / 'runtime.tar.gz'
        archive.touch()
        os.utime(archive, (1000 + n, 1000 + n))
        (folder / 'candidate-image-id').write_text(iid)
        receipt = dict(image_id=iid, controller=dict(phase='active'), leader=True, previous='stopped',
                       version=version, commit=revision, http='open', target_health='healthy',
                       checked_utc=f'2026-12-29T00:{n:02d}:00+00:00')
        (folder / 'released.json').write_text(json.dumps(receipt))
        return 'sub2api:' + tag, iid, archive

    def inventory(self):
        images = {n: self.release(n) for n in range(10)}
        history = [dict(image_id=value[1]) for n, value in images.items() if n != 4]
        (self.private / 'state.json').write_text(json.dumps(dict(stopped_processes=history)))
        (self.private / 'config.json').write_text(json.dumps({'slot': images[5][1]}))
        (self.private.parent / 'compose.json').write_text(json.dumps({'image': images[1][0]}))
        # Keep #7 by publication date even when Docker orders images differently.
        listing = '\n'.join(f'{images[n][1]} {images[n][0]}' for n in (9, 8, 6, 7, 5, 4, 3, 2, 1, 0))
        self.cli.side_effect = ['container', images[2][1], listing] * 12
        pins = {images[6][1], '000000003'}
        return images, pins

    def test_candidates_exclude_actual_refs_live_containers_pins_and_newest(self):
        images, pins = self.inventory()
        self.assertEqual(list(artifacts.image_candidates(pins)), [images[0]])

    def test_failed_builds_cannot_displace_any_of_three_successful_releases(self):
        images = {n: self.release(n) for n in range(10, 17)}
        history = [dict(image_id=images[n][1]) for n in (10, 11, 12, 14, 15)]
        state = dict(stopped_processes=history, cutover=dict(
            old_identity={'image_id': images[12][1]}, target_identity={'image_id': images[13][1]}))
        (self.private / 'state.json').write_text(json.dumps(state))
        (self.private / 'config.json').write_text('{}')
        (self.private.parent / 'compose.json').write_text('{}')
        # Missing, partial and unconfirmed deployments precede the three real
        # releases in the Docker listing. #16 also has a leftover container.
        images[14][2].with_name('released.json').unlink()
        images[15][2].with_name('released.json').write_text('{')
        # An unrelated timestamp update must not promote the oldest release.
        os.utime(images[10][2], (9000, 9000))
        listing = '\n'.join(f'{iid} {ref}' for ref, iid, _ in reversed(images.values()))
        self.cli.side_effect = ['leftover', images[16][1], listing]
        self.assertEqual(list(artifacts.image_candidates({images[12][1], images[13][1]})),
                         [images[10]])

    def test_container_inventory_must_be_complete(self):
        self.inventory()
        self.cli.side_effect = ['one two', self.iid]
        with self.assertRaisesRegex(RuntimeError, 'Incomplete container'):
            list(artifacts.image_candidates(set()))

    def test_candidates_require_complete_matching_release_in_exact_directory(self):
        images, pins = self.inventory()
        folder = images[0][2].parent
        receipt = folder / 'released.json'
        original = json.loads(receipt.read_text())
        for change in (dict(controller=dict(phase='waiting_ingress')), dict(leader=False),
                       dict(previous='draining'), dict(image_id=images[1][1]), dict(commit='f' * 40),
                       dict(version='0.2.32-monas.7'), dict(checked_utc='undated'),
                       dict(target_health='starting'), dict(http='draining')):
            with self.subTest(change=change):
                receipt.write_text(json.dumps({**original, **change}))
                self.assertEqual(list(artifacts.image_candidates(pins)), [])
        receipt.unlink()
        self.assertEqual(list(artifacts.image_candidates(pins)), [])
        receipt.write_text(json.dumps(original))
        folder.rename(folder.with_name('other-' + folder.name))
        self.assertEqual(list(artifacts.image_candidates(pins)), [])

    def test_package_and_executable_hashes(self):
        self.package()
        self.assertIn(self.archive, artifacts.verify_package(self.archive, self.expected))
        with self.assertRaises(RuntimeError):
            artifacts.verify_package(self.archive, '0' * 64)
        self.archive.with_name('archive.sha256').write_text('0' * 64 + '  runtime.tar.gz\n')
        with self.assertRaises(RuntimeError):
            artifacts.verify_package(self.archive, self.expected)
        for names in (('sub2api',), ('sub2api', 'carpool-release', 'sub2api'),
                      ('sub2api', 'carpool-release', '../outside')):
            self.package(names)
            with self.assertRaises(RuntimeError):
                artifacts.verify_package(self.archive, self.expected)

    def test_reject_changed_image_or_tag(self):
        labels = {'org.opencontainers.image.revision': '123456789' + '0' * 31,
                  'org.opencontainers.image.version': '0.2.32-monas.5',
                  'com.monas.binary-sha256': self.expected}
        image = dict(Id=self.iid, RepoTags=[self.ref], Config=dict(Labels=labels))
        self.cli.return_value = json.dumps([image])
        self.assertEqual(artifacts.inspect_image(self.ref, self.iid), self.expected)
        for change in (dict(Id='sha256:' + '2' * 64), dict(RepoTags=[self.ref, 'other']),
                       dict(Config=dict(Labels={**labels, 'org.opencontainers.image.revision': '0' * 40}))):
            self.cli.return_value = json.dumps([{**image, **change}])
            with self.assertRaises(RuntimeError):
                artifacts.inspect_image(self.ref, self.iid)

    def test_image_preview_and_revalidation_before_removal(self):
        self.package()
        self.patched('ensure_idle').return_value = set()
        inspect = self.patched('inspect_image')
        inspect.return_value = self.expected
        candidates = self.patched('image_candidates')
        approved = [(self.ref, self.iid, self.archive)]
        candidates.return_value = approved
        artifacts.reclaim_images(False)
        inspect.assert_called_once_with(self.ref, self.iid)
        self.cli.assert_not_called()
        candidates.side_effect = [approved, []]
        with self.assertRaises(RuntimeError):
            artifacts.reclaim_images(True)
        self.cli.assert_not_called()
        candidates.side_effect = None
        artifacts.reclaim_images(True)
        self.cli.assert_called_once_with('docker', 'image', 'rm', '--no-prune', self.ref)
        self.assertTrue(self.archive.exists())

    def test_cli_defaults_to_preview(self):
        (self.private / 'state.json.lock').touch()
        self.patched('ensure_idle')
        for kind in ('cache', 'images'):
            action = self.patched('reclaim_' + kind)
            with patch.object(os, 'geteuid', return_value=0), patch('sys.argv', ['artifacts', kind]):
                artifacts.main()
            action.assert_called_once_with(False)
        self.cli.assert_not_called()


if __name__ == '__main__':
    unittest.main()

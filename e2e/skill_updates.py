"""Run after the web build. Exercise the same HTTP manifest and helper an installed host uses."""
import hashlib
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from threading import Thread
import unittest

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / 'web/dist'


class SkillUpdates(unittest.TestCase):
    def test_migrate_and_retry_a_partial_release(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            site = root / 'station'
            shutil.copytree(DIST / 'skills/desktop-pet', site / 'skills/desktop-pet')
            shutil.copy(DIST / 'skills/sync.py', site / 'skills/sync.py')
            manifest = json.loads((DIST / 'skill-releases.json').read_bytes())
            published = site / 'skill-releases.json'
            published.write_text(json.dumps(manifest))
            dest = root / 'installed'
            dest.mkdir()
            (dest / 'SKILL.md').write_text('---\nname: blue-star-desktop-pet\ndescription: 旧技能\n---\n', encoding='utf-8')
            (dest / 'auth-header.desktop').write_text('later')

            class Handler(SimpleHTTPRequestHandler):
                def __init__(self, *args):
                    super().__init__(*args, directory=str(site))
                def log_message(self, *args):
                    pass

            http = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
            thread = Thread(target=http.serve_forever, daemon=True)
            thread.start()

            def call(helper, *args):
                return json.loads(subprocess.check_output([sys.executable, str(helper), *args]))

            helper = dest / 'sync.py'
            try:
                first = call(site / 'skills/sync.py', '--station', 'http://127.0.0.1:' + str(http.server_port),
                             '--skill', 'blue-star-desktop-pet', '--directory', str(dest))
                self.assertEqual(first['status'], 'updated')
                self.assertIn('notice', first)
                self.assertNotIn('notice', call(helper))
                old_script = Path(first['guide']).with_name('pet.py')
                new_bytes = old_script.read_bytes() + b'\n# test release\n'
                release = manifest['skills']['blue-star-desktop-pet']
                files = release['files']
                next(f for f in files if f['path'] == 'pet.py')['sha256'] = hashlib.sha256(new_bytes).hexdigest()
                release['version'] = hashlib.sha256(''.join(f['path']+'\t'+f['sha256']+'\n' for f in files).encode()).hexdigest()
                published.write_text(json.dumps(manifest))
                broken = call(helper)
                self.assertEqual((broken['status'], broken['guide']), ('cached', first['guide']))
                (site / 'skills/desktop-pet/pet.py').write_bytes(new_bytes)
                updated = call(helper)
                self.assertEqual(updated['status'], 'updated')
                self.assertNotIn('notice', updated)
                self.assertEqual(Path(updated['guide']).with_name('pet.py').read_bytes(), new_bytes)
                self.assertNotEqual(old_script.read_bytes(), new_bytes)
            finally:
                http.shutdown()
                http.server_close()
                thread.join()
            self.assertEqual(call(helper)['guide'], updated['guide'])
            self.assertEqual((dest / 'auth-header.desktop').read_text(), 'later')


if __name__ == '__main__':
    unittest.main()

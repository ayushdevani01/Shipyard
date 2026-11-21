import importlib.util
from pathlib import Path
import tempfile
import unittest
import zipfile

spec = importlib.util.spec_from_file_location('cento_import', Path(__file__).resolve().parents[1] / 'import-cento.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ImportTests(unittest.TestCase):
    def test_complete_pinned_import_and_idempotence(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            templates = root / 'templates'
            (templates / 'react-vite').mkdir(parents=True)
            (templates / 'react-vite/AGENTS.md').write_text('Edit src/App.jsx')
            lock = root / 'lock.json'
            lock.write_text('{"name":"@koative/roast"}')
            archive = root / 'cento.zip'
            prefix = f'cento-{module.REVISION}'
            with zipfile.ZipFile(archive, 'w') as source:
                for index in range(100):
                    slug = f'theme-{index}'
                    theme = f'{prefix}/themes/{slug}'
                    source.writestr(theme + '/package.json', '{"name":"@koative/' + slug + '"}')
                    source.writestr(theme + '/vite.config.ts', 'defineConfig({ plugins: [react()], base: "./" })')
                    source.writestr(theme + '/src/assets/photo.webp', b'original-media')
                    source.writestr(theme + '/LICENSE', 'license remains intact')
                    source.writestr(f'{prefix}/public/previews/{slug}.webp', b'preview')
            module.import_starters(templates, lock, archive)
            module.import_starters(templates, lock, archive)
            result = templates / 'cento/theme-99'
            self.assertEqual((result / 'src/assets/photo.webp').read_bytes(), b'original-media')
            self.assertEqual((result / 'AGENTS.md').read_text(), 'Edit src/App.tsx')
            self.assertIn('SHIPYARD_PREVIEW_BASE_PATH', (result / 'vite.config.ts').read_text())
            self.assertIn('@koative/theme-99', (result / 'package-lock.json').read_text())
            self.assertEqual((result / 'LICENSE').read_text(), 'license remains intact')
            self.assertEqual((templates / 'cento/previews/react-cento-theme-99.webp').read_bytes(), b'preview')

    def test_archive_cannot_write_outside_staging(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            archive = root / 'bad.zip'
            with zipfile.ZipFile(archive, 'w') as source:
                source.writestr(f'cento-{module.REVISION}/../../escape', 'invalid')
            with self.assertRaisesRegex(ValueError, 'archive path'):
                module.import_starters(root / 'templates', root / 'lock.json', archive)
            self.assertFalse((root / 'escape').exists())
            self.assertFalse((root / 'templates/cento').exists())


if __name__ == '__main__':
    unittest.main()

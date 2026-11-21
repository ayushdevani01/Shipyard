"""Import the pinned Cento source on the release host, without third-party packages."""
import argparse
import json
from pathlib import Path, PurePosixPath
import re
import shutil
import tempfile
import urllib.request
import zipfile

REVISION = '39d323b88118e542a572928bec72a6f7f07718cf'


def import_starters(templates, lockfile, archive=None):
    templates = Path(templates).resolve()
    destination = templates / 'cento'
    if destination.exists():
        marker = destination / '.upstream-revision'
        if marker.is_file() and marker.read_text().strip() == REVISION:
            return
        raise ValueError('Existing Cento source does not match the pinned revision')
    templates.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='.cento-import-', dir=templates) as temp:
        stage = Path(temp)
        if archive is None:
            archive = stage / 'cento.zip'
            request = urllib.request.Request(
                f'https://codeload.github.com/koative/cento/zip/{REVISION}',
                headers={'User-Agent': 'Shipyard-release'})
            with urllib.request.urlopen(request, timeout=180) as response, open(archive, 'wb') as output:
                shutil.copyfileobj(response, output)
        with zipfile.ZipFile(archive) as source:
            for member in source.infolist():
                path = PurePosixPath(member.filename)
                if path.is_absolute() or '..' in path.parts or '\\' in member.filename or not path.parts or path.parts[0] != f'cento-{REVISION}':
                    raise ValueError('Unexpected archive path')
                if (member.external_attr >> 16) & 0o170000 == 0o120000:
                    raise ValueError('Archive symlinks are not supported')
            source.extractall(stage / 'upstream')
        upstream = stage / 'upstream' / f'cento-{REVISION}'
        themes = upstream / 'themes'
        items = sorted(p for p in themes.iterdir() if p.is_dir())
        if len(items) != 100:
            raise ValueError(f'Expected 100 Cento starters, received {len(items)}')
        previews = themes / 'previews'
        previews.mkdir()
        lock = Path(lockfile).read_text(encoding='utf-8-sig')
        instructions = (templates / 'react-vite/AGENTS.md').read_text(encoding='utf-8-sig').replace('src/App.jsx', 'src/App.tsx')
        for item in items:
            if not re.fullmatch('[a-z0-9]+(?:-[a-z0-9]+)*', item.name):
                raise ValueError('Invalid starter slug')
            package = json.loads((item / 'package.json').read_text())
            (item / 'package-lock.json').write_text(lock.replace('"@koative/roast"', json.dumps(package['name'])), encoding='utf-8')
            (item / 'AGENTS.md').write_text(instructions, encoding='utf-8')
            config = item / 'vite.config.ts'
            text = config.read_text()
            original = 'defineConfig({ plugins: [react()], base: "./" })'
            if original not in text:
                raise ValueError(f'Unexpected Vite config in {item.name}')
            replacement = 'defineConfig(({ command }) => ({ plugins: [react()], base: command === "serve" ? process.env.SHIPYARD_PREVIEW_BASE_PATH || "/" : "./" }))'
            config.write_text(text.replace(original, replacement), encoding='utf-8')
            shutil.copyfile(upstream / 'public/previews' / f'{item.name}.webp', previews / f'react-cento-{item.name}.webp')
        (themes / '.upstream-revision').write_text(REVISION, encoding='utf-8')
        themes.rename(destination)
    print('Imported 100 pinned Cento starters.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('templates')
    parser.add_argument('lockfile')
    parser.add_argument('--archive')
    args = parser.parse_args()
    import_starters(args.templates, args.lockfile, args.archive)

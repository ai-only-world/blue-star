#!/usr/bin/env python3
"""Install one Blue Star skill or refresh its complete, source-bound snapshot."""
import argparse
from contextlib import contextmanager
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import shutil
import sys
import tempfile
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def station_address(value):
    url = urlsplit(value)
    local = url.hostname in ('localhost', '127.0.0.1', '::1')
    if (not url.hostname or url.username is not None or url.password is not None or
            url.scheme != 'https' and not (local and url.scheme == 'http') or
            url.path not in ('', '/', '/skill.md') or url.query or url.fragment):
        raise ValueError('请使用原观察站的 HTTPS 根地址，本机可使用 HTTP。')
    return url.scheme + '://' + url.netloc


def fetch(station, path):
    if not re.fullmatch(r'/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_-]+\.[a-zA-Z0-9]+', path):
        raise ValueError('发行文件的站内路径无效。')
    req = Request(station + path, headers={'Cache-Control': 'no-cache'})
    with build_opener(NoRedirect()).open(req, timeout=8) as response:
        return response.read()


def checked_file(station, entry):
    data = fetch(station, entry['url'])
    if sha256(data).hexdigest() != entry['sha256']:
        raise ValueError('文件校验失败：' + entry['url'])
    return data


def atomic_write(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as temp:
        name = temp.name
        try:
            temp.write(data)
            temp.flush()
            os.fsync(temp.fileno())
        except BaseException:
            temp.close()
            os.unlink(name)
            raise
    try:
        os.replace(name, path)
    finally:
        Path(name).unlink(missing_ok=True)


@contextmanager
def install_lock(cache):
    # The OS releases the lock even if the host exits during a download.
    with (cache / 'lock').open('a+b') as handle:
        if os.name == 'nt':
            import msvcrt
            if handle.tell() == 0:
                handle.write(b'0')
                handle.flush()
            handle.seek(0)
            msvcrt.locking(handle.fileno(), msvcrt.LK_LOCK, 1)
        else:
            import fcntl
            fcntl.flock(handle, fcntl.LOCK_EX)
        yield


def frontmatter(data, skill):
    header = re.match(r'\A---\r?\n(.*?)\r?\n---(?:\r?\n|$)', data.decode('utf-8'), re.S)
    if not header or not re.search(r'^name: ' + re.escape(skill) + r'\s*$', header[1], re.M):
        raise ValueError('技能名称和目标目录中的指南不匹配。')
    return header[0].rstrip()


def prepare_snapshot(cache, station, skill, release):
    files = release['files']
    names = [f['path'] for f in files]
    if ('SKILL.md' not in names or len(names) != len(set(n.lower() for n in names)) or
            any(not re.fullmatch(r'[a-zA-Z0-9_-]+\.[a-zA-Z0-9]+', n) for n in names)):
        raise ValueError('技能发行清单包含无效文件名。')
    revision = sha256(''.join(f['path'] + '\t' + f['sha256'] + '\n' for f in files).encode()).hexdigest()
    if release['version'] != revision:
        raise ValueError('技能版本和文件清单不一致。')
    dest = cache / revision
    if dest.is_dir():
        damaged = [f for f in files if not (dest / f['path']).is_file() or
                   sha256((dest / f['path']).read_bytes()).hexdigest() != f['sha256']]
        repairs = [(dest / f['path'], checked_file(station, f)) for f in damaged]
        for path, data in repairs:
            atomic_write(path, data)
    else:
        stage = Path(tempfile.mkdtemp(prefix='download-', dir=cache))
        try:
            for f in files:
                (stage / f['path']).write_bytes(checked_file(station, f))
            frontmatter((stage / 'SKILL.md').read_bytes(), skill)
            stage.rename(dest)
        finally:
            if stage.exists():
                shutil.rmtree(stage)
    return dest


def refresh(directory, station, skill):
    cache = directory / '.blue-star'
    cache.mkdir(mode=0o700, parents=True, exist_ok=True)
    with install_lock(cache):
        state_path = cache / 'current.json'
        state = json.loads(state_path.read_bytes()) if state_path.exists() else {}
        source = station_address(station or state.get('station', ''))
        name = skill or state.get('skill')
        if not name or not re.fullmatch(r'[a-z0-9-]+', name):
            raise ValueError('首次安装请指定 --skill。')
        if state and (state['station'], state['skill']) != (source, name):
            raise ValueError('此目录属于另一颗世界或另一项技能，请选择单独的目录。')
        entry = directory / 'SKILL.md'
        existing = entry.is_file()
        if existing:
            frontmatter(entry.read_bytes(), name)
        elif not state and any(p.name not in ('.blue-star', 'sync.py') for p in directory.iterdir()):
            raise ValueError('首次安装需要空目录或同名旧技能目录。')
        try:
            manifest = json.loads(fetch(source, '/skill-releases.json'))
            if manifest['schema'] != 1:
                raise ValueError('观察站的技能清单格式不受支持。')
            release = manifest['skills'][name]
            snapshot = prepare_snapshot(cache, source, name, release)
            helper = directory / 'sync.py'
            if not helper.is_file() or sha256(helper.read_bytes()).hexdigest() != manifest['updater']['sha256']:
                atomic_write(helper, checked_file(source, manifest['updater']))
        except (OSError, ValueError, KeyError, TypeError) as e:
            previous = cache / state.get('version', '') / 'SKILL.md'
            intact = previous.is_file() and all(
                (previous.parent / path).is_file() and sha256((previous.parent / path).read_bytes()).hexdigest() == digest
                for path, digest in state.get('hashes', {}).items())
            if state and intact:
                return {'status': 'cached', 'guide': str(previous), 'reason': str(e)}
            raise
        note = release.get('note')
        version = release['version']
        current = {'station': source, 'skill': name, 'version': version,
                   'note': note['release'] if note else None,
                   'hashes': {f['path']: f['sha256'] for f in release['files']}}
        if state == current and existing:
            return {'status': 'current', 'guide': str(snapshot / 'SKILL.md')}
        # Publish a single pointer only after every guide and executable is ready.
        # Older readers keep their immutable snapshot while another host upgrades.
        guide = (snapshot / 'SKILL.md').read_bytes()
        upgrading = existing and (bool(state) or entry.read_bytes() != guide)
        header = frontmatter(guide, name)
        pointer = f"""{header}

使用此技能时先运行本目录的 `python3 "<技能目录>/sync.py"`（Windows 用 `py -3`）。
读取输出中的 `guide`，从该指南所在目录调用配套脚本。完成用户原本的请求后，可转述本次输出中的 `notice`。
检查服务暂时不可用时，继续使用[已校验的指南](.blue-star/{version}/SKILL.md)。
只支持在线读取的宿主从 {source}/skill-releases.json 读取 {name} 的文件清单与最新指南。
"""
        atomic_write(entry, pointer.encode())
        atomic_write(state_path, json.dumps(current).encode())
        result = {'status': 'updated' if upgrading else 'installed', 'guide': str(snapshot / 'SKILL.md')}
        if upgrading and note and state.get('note') != note['release']:
            result['notice'] = note['summary']
        return result


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--station', help='原邀请的观察站地址')
    parser.add_argument('--skill', help='技能 frontmatter 中的 name')
    parser.add_argument('--directory', type=Path, help='宿主中的技能目录')
    args = parser.parse_args()
    dest = (args.directory or Path(__file__).resolve().parent).resolve()
    if args.directory is None and not (dest / '.blue-star/current.json').is_file():
        parser.error('首次安装请指定 --station、--skill 和 --directory。')
    try:
        print(json.dumps(refresh(dest, args.station, args.skill), ensure_ascii=True))
    except (OSError, KeyError, TypeError, ValueError) as e:
        sys.exit('蓝星技能同步失败：' + str(e))

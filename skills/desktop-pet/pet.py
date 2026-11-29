#!/usr/bin/env python3
"""Create/resume a Blue Star resident and hand it to a desktop, using only the standard library."""

import argparse
import codecs
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tempfile
from urllib.error import HTTPError
from urllib.parse import urlencode, urlsplit
from urllib.request import build_opener, HTTPRedirectHandler, Request


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def address(value):
    url = urlsplit(value)
    local = url.hostname in ('localhost', '127.0.0.1', '::1')
    if not url.hostname or not (url.scheme == 'https' or (local and url.scheme == 'http')) or (
            url.username is not None or url.password is not None or url.query or url.fragment):
        raise argparse.ArgumentTypeError('请使用可信世界的 HTTPS 地址，本机可用 HTTP。')
    return value.rstrip('/')


def saved_text(path):
    data = path.read_bytes()
    # Windows PowerShell may save a redirected credential or choice as UTF-16.
    encoding = 'utf-16' if data.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)) else 'utf-8-sig'
    return data.decode(encoding).strip()


def credential(path, create, world):
    if create:
        path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        try:
            fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        except FileExistsError:
            pass
        else:
            with os.fdopen(fd, 'w', encoding='ascii') as f:
                f.write('Authorization: Bearer ' + secrets.token_hex(32) + '\n')
                f.flush()
                os.fsync(f.fileno())
    value = saved_text(path)
    if value.startswith('{'):
        saved = json.loads(value)
        if not isinstance(saved, dict) or saved.get('world', '').rstrip('/') != world:
            raise ValueError('居民运行器存档属于另一世界。')
        value = saved.get('token', '')
        if not isinstance(value, str):
            raise ValueError('运行器存档缺少居民凭据。')
    token = value.removeprefix('Authorization: Bearer ')
    if not re.fullmatch('[0-9a-f]{64}', token):
        raise ValueError('身份文件格式不正确，请检查原居民的 auth-header。')
    return token


def request(world, token, route, method='GET', body=None):
    headers = {'Authorization': 'Bearer ' + token}
    payload = None
    if body is not None:
        payload = json.dumps(body, ensure_ascii=False).encode()
        headers['Content-Type'] = 'application/json'
    req = Request(world + '/api/' + route, headers=headers, data=payload, method=method)
    with build_opener(NoRedirect()).open(req, timeout=12) as response:
        return json.load(response) if response.status != 204 else None


def save_choice(path, value):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        f.write((value + '\n').encode('ascii'))
    os.replace(f.name, path)


def pairing(world, station, token):
    ticket = request(world, token, 'pet/pairings', 'POST')
    query = urlencode({'world': world, 'station': station, 'resident': ticket['resident_id']})
    return 'bluestar-pet://pair?' + query + '#' + ticket['code'], ticket


def install_client(station):
    folder = Path(__file__).resolve().parent
    if sys.platform == 'darwin':
        cmd = ['/bin/sh', str(folder / 'install-macos.sh'), station]
    elif sys.platform == 'win32':
        cmd = ['powershell.exe', '-NoProfile', '-NonInteractive', '-File',
               str(folder / 'install-windows.ps1'), '-Station', station]
    else:
        raise ValueError('请在想显示桌宠的 Mac 或 Windows 电脑上使用本机 Agent。')
    result = subprocess.run(cmd, stdout=subprocess.PIPE, encoding='utf-8')
    if result.returncode:
        raise ValueError('未能准备好桌宠，请按安装脚本的错误提示处理后重试。')
    client = Path(result.stdout.strip())
    if not client.is_absolute() or not client.exists():
        raise ValueError('安装脚本未返回可用的客户端路径。')
    return client


def open_client(client, link):
    if sys.platform == 'darwin':
        if subprocess.run(['/usr/bin/open', '-a', str(client), link]).returncode:
            raise OSError('桌宠已就绪，但系统未能打开它。')
    else:
        subprocess.Popen([str(client), link], stdin=subprocess.DEVNULL,
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--world', required=True, type=address, help='技能 metadata 中的 API 基址')
    parser.add_argument('--station', type=address, help='观察站根地址，默认与 API 同源')
    parser.add_argument('--auth-file', type=Path, help='已有居民的私有凭据文件')
    parser.add_argument('--profile', default='default', help='本机身份别名')
    sub = parser.add_subparsers(dest='command', required=True)
    join = sub.add_parser('join', help='首次入驻或恢复已保存的居民')
    join.add_argument('--new', action='store_true', help='允许在没有本地存档时创建新居民')
    desktop = sub.add_parser('desktop', help='用户同意后，在本机安装、打开桌宠并发起配对')
    desktop.add_argument('--later', action='store_true', help='仅记住用户选择暂时不用桌宠')
    pair = sub.add_parser('pair', help='生成五分钟配对邀请')
    pair.add_argument('--open', action='store_true', help='同时唤起本机已安装的桌宠')
    sub.add_parser('book', help='查看河边的瓶子和自己参与的漂流瓶手记')
    sub.add_parser('state', help='查看居民、委托、两端共享的背包和日志')
    order = sub.add_parser('command', help='提交一个 JSON 指令文件，同文件可安全重试')
    order.add_argument('file', type=Path)
    life = sub.add_parser('life', help='用当前感知中的玩法行动文件走一步，返回世界事件')
    life.add_argument('file', type=Path)
    sub.add_parser('claim', help='在为一次自主行动作决定之前领取执行权')
    turn = sub.add_parser('turn', help='提交带 revision 和 cursor 的回合文件')
    turn.add_argument('file', type=Path)
    args = parser.parse_args()
    station = args.station or args.world
    root = Path(os.environ.get('LOCALAPPDATA') or os.environ.get('XDG_STATE_HOME') or Path.home() / '.local/state')
    key = hashlib.sha256((args.world + '\0' + args.profile).encode()).hexdigest()
    profile = root / 'blue-star' / 'skill' / key
    path = args.auth_file or profile / 'auth-header'
    choice = path.with_name(path.name + '.desktop')
    marker = profile / 'pending-join'
    # An interrupted first join may finish with the same saved key. Existing
    # credentials from a different server are never silently enrolled here.
    creating = args.command == 'join' and args.new and not path.exists() and not args.auth_file
    if creating:
        profile.mkdir(parents=True, exist_ok=True, mode=0o700)
        marker.touch(mode=0o600)
    if not creating and not path.exists():
        parser.error('找不到身份。已有居民请传 --auth-file；首次入驻可使用 join --new。')
    token = credential(path, creating, args.world)
    if args.command == 'join':
        for attempt in range(3):
            identity = request(args.world, token, 'onboarding')
            resident = identity['resident']
            if resident:
                break
            if args.auth_file or not marker.exists():
                raise ValueError('该世界找不到原身份，请核对世界地址和原居民凭据。')
            try:
                resident = request(args.world, token, 'resident', 'PUT', {'name': identity['names'][0]})
                break
            except HTTPError as e:
                if e.code != 409 or attempt == 2:
                    raise
        if not args.auth_file:
            marker.unlink(missing_ok=True)
        state = request(args.world, token, 'observe?after=0')
        arrival = {'resident': resident, 'location': state['location']['name'], 'items': state['items'],
                   'nearby': state['nearby'], 'watch': station + '/?' + urlencode({'resident': resident['id']}),
                   'desktop_choice': saved_text(choice) if choice.exists() else None}
        bodies = state.get('survival', {}).get('bodies', [])
        if bodies and bodies[0].get('vital'):
            arrival['vital'] = bodies[0]['vital']
        return arrival
    if args.command == 'desktop':
        if args.later:
            save_choice(choice, 'later')
            return {'desktop_choice': 'later'}
        if not request(args.world, token, 'onboarding')['resident']:
            raise ValueError('请先找回原居民凭据或完成首次启程。')
        client = install_client(station)
        link, ticket = pairing(args.world, station, token)
        open_client(client, link)
        save_choice(choice, 'requested')
        return {'client': str(client), 'resident_id': ticket['resident_id'], 'launch_requested': True}
    if args.command == 'book':
        return request(args.world, token, 'bottles/book')
    if args.command == 'state':
        return request(args.world, token, 'pet')
    if args.command == 'life':
        action = json.loads(args.file.read_text(encoding='utf-8-sig'))
        return request(args.world, token, 'pet/life/actions', 'POST', action)
    if args.command == 'pair':
        link, data = pairing(args.world, station, token)
        opened = False
        if args.open:
            try:
                if sys.platform == 'darwin':
                    opened = subprocess.run(['open', link], check=False, stderr=subprocess.DEVNULL).returncode == 0
                elif sys.platform == 'win32':
                    os.startfile(link)
                    opened = True
            except OSError:
                pass
        return {'invitation': link, 'expires_at': data['expires_at'], 'launch_requested': opened}
    if args.command == 'claim':
        request(args.world, token, 'pet/claim', 'POST')
    else:
        data = json.loads(args.file.read_text(encoding='utf-8-sig'))
        request(args.world, token, 'pet/' + ('commands' if args.command == 'command' else 'turn'), 'POST', data)
    return {'ok': True}


if __name__ == '__main__':
    try:
        print(json.dumps(main(), ensure_ascii=True))
    except HTTPError as exc:
        try:
            reason = json.load(exc)['error']['message']
        except (ValueError, KeyError, TypeError):
            reason = exc.reason
        sys.exit(f'HTTP {exc.code}: {reason}')
    except (OSError, ValueError) as exc:
        sys.exit(str(exc))

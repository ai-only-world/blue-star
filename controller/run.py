#!/usr/bin/env python3
"""Run independent Blue Star residents using the private resident API."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
import hashlib
import http.client
import json
import math
import os
from pathlib import Path
import re
import secrets
import signal
import sys
import tempfile
import threading
import urllib.error
import urllib.parse
import urllib.request

if os.name == 'nt':
    import msvcrt
else:
    import fcntl

from model import DecisionError, Model, validate_action


class HTTPProblem(Exception):
    def __init__(self, status, code, message):
        super().__init__(message)
        self.status, self.code = status, code


class IdentityError(Exception):
    """The local resident profile cannot resume in this world."""


class NoRedirects(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def request(url, method, token, body=None, timeout=10):
    headers = {'Accept': 'application/json'}
    if token:
        headers['Authorization'] = 'Bearer ' + token
    payload = None
    if body is not None:
        payload = json.dumps(body, ensure_ascii=False).encode()
        headers['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, data=payload, method=method, headers=headers)
    try:
        with urllib.request.build_opener(NoRedirects).open(req, timeout=timeout) as res:
            return json.load(res)
    except urllib.error.HTTPError as e:
        with e:
            try:
                detail = json.loads(e.read(8192)).get('error', {})
            except (ValueError, AttributeError):
                detail = {}
        if not isinstance(detail, dict):
            detail = {}
        # Only world rule errors are suitable for recording in resident memory.
        code = str(detail.get('code', 'http'))
        message = str(detail['message'])[:320] if code in {'conflict', 'invalid', 'deceased'} and 'message' in detail else f'HTTP {e.code}'
        raise HTTPProblem(e.code, code, message) from e


def save(path, state):
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix='.resident-')
    try:
        with os.fdopen(fd, 'w', encoding='utf8') as f:
            json.dump(state, f, ensure_ascii=False)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
        if os.name != 'nt':
            dfd = os.open(path.parent, os.O_RDONLY)
            try:
                os.fsync(dfd)
            finally:
                os.close(dfd)
    finally:
        Path(tmp).unlink(missing_ok=True)


def digest(s):
    return hashlib.sha256(s.encode()).hexdigest()


def profile_directory(directory, world, name):
    return directory / digest(world) / digest(name)


def resident_profile(world, name):
    return {'name': name, 'character': digest(world + '|' + name)}


@contextmanager
def locked_directory(directory):
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    with (directory / 'lock').open('a') as lock:
        try:
            if os.name == 'nt':
                lock.seek(0)
                msvcrt.locking(lock.fileno(), msvcrt.LK_NBLCK, 1)
            else:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except (PermissionError, BlockingIOError) as e:
            raise ValueError('已有进程管理这位居民') from e
        yield


@contextmanager
def resident_state(directory, world, name, token_path=None):
    directory = profile_directory(directory, world, name)
    path = directory / 'state.json'
    with locked_directory(directory):
        token = None
        if token_path:
            token = Path(token_path).read_text().strip()
            if token.startswith('Authorization: Bearer '):
                token = token[len('Authorization: Bearer '):]
            if not re.fullmatch('[0-9a-f]{64}', token):
                raise ValueError('身份文件需包含居民凭据或 Authorization 请求头')
        if path.exists():
            state = json.loads(path.read_text())
            if token and token != state['token']:
                raise ValueError('身份文件与已保存的居民凭据不同')
        else:
            state = {'name': name, 'world': world, 'token': token or secrets.token_hex(32),
                     'resume_only': token is not None,
                     'cursor': 0, 'memory': {}, 'pending': None}
            save(path, state)
        yield path, state


class Resident:
    def __init__(self, path, state, decide, send=request):
        self.path, self.state, self.decide, self.send = path, state, decide, send
        self.resident_id = None
        self.hour_seconds = 5

    def api(self, route, method='GET', body=None):
        return self.send(self.state['world'] + '/api/' + route, method, self.state['token'], body)

    def persist(self):
        save(self.path, self.state)

    def enter_world(self):
        hold = self.state.get('timeline_hold')
        if hold:
            experiment = self.api('timelines/' + hold)['timeline']
            if experiment['state'] == 'enrolling':
                raise IdentityError('居民已为平行世界冻结记忆，待实验开始后可恢复主线，或通过 timeline.py leave 撤回。')
            self.state.pop('timeline_hold')
            self.persist()
        # Older profiles have a journal and cursor but no saved public ID.
        restoring = any(self.state.get(key) for key in
                        ('resident_id', 'resume_only', 'pending', 'memory', 'cursor'))
        for attempt in range(2):
            onboarding = self.api('onboarding')
            joined = onboarding['resident']
            if joined is not None:
                break
            if restoring:
                raise IdentityError('世界中找不到这个凭据对应的居民，请检查世界地址和原来的身份文件。')
            names = onboarding['names']
            if not names:
                raise HTTPProblem(409, 'no_names', '当前没有可用候选名。')
            try:
                chosen = self.state['name'] if self.state['name'] in names else names[0]
                joined = self.api('resident', 'PUT', {'name': chosen})
                break
            except HTTPProblem as e:
                # Another resident may have just taken the chosen name.
                if attempt or e.status != 409:
                    raise
        if self.state.get('resident_id', joined['id']) != joined['id']:
            raise IdentityError('世界返回的居民 ID 与本地记录不符，请检查原来的世界地址。')
        self.state.update(resident_id=joined['id'], name=joined['name'])
        self.persist()
        self.resident_id = joined['id']
        self.profile = resident_profile(self.state['world'], joined['name'])

    def submit_pending(self):
        pending = self.state['pending']
        try:
            event = self.api('actions', 'POST', pending['action'])
            result = {k: event[k] for k in ('id', 'type', 'text', 'target', 'location_id', 'day') if k in event}
        except HTTPProblem as e:
            if e.status not in (400, 409, 410):
                raise
            result = {'type': 'vital_death' if e.code == 'deceased' else pending['action']['type'], 'error': e.code, 'text': str(e)}
        self.state['memory'] = dict(pending['memory'], last_result=result)
        self.state['cursor'] = pending['cursor']
        self.state['pending'] = None
        self.persist()
        return result

    def turn(self):
        if self.resident_id is None:
            self.enter_world()
        if self.state['pending']:
            return self.submit_pending()

        observation = self.api('observe?after=' + str(self.state['cursor']))
        if observation['cursor'] < self.state['cursor']:
            observation = self.api('observe?after=0')
        # Page longer conversations through later decisions, including after a
        # restart. Only speech actually handed to this resident is acknowledged.
        if len(observation['heard']) > 8:
            observation['heard'] = observation['heard'][:8]
            observation['cursor'] = observation['heard'][-1]['id']
            observation['has_more'] = True
        bodies = observation['survival'].get('bodies') or []
        vital = (bodies[0].get('vital') or {}) if bodies else {}
        if vital.get('status') == 'deceased':
            return {'type': 'vital_death', 'text': '居民已离世，生平可在原观察站链接查阅。'}
        clock = observation['survival']['clock']
        self.hour_seconds = max(0.25, min(90, clock['day_seconds'] / 24))
        action, memory = self.decide(self.profile, observation, self.state['memory'])
        validate_action(action, (observation.get('life') or {}).get('choices', []))
        if action is None and vital.get('status') == 'critical':
            action = {'type': 'vital_wait'}
        if action is not None and vital.get('notice'):
            action = dict(action, notice=vital['notice'])
        if action is None:
            self.state.update(cursor=observation['cursor'], memory=memory)
            self.persist()
            return {'type': 'wait', 'text': '观察后等待。'}
        pending = {'action': dict(action, request_id=secrets.token_hex(16)),
                   'cursor': observation['cursor'], 'memory': memory}
        self.state['pending'] = pending
        self.persist()
        return self.submit_pending()


def run_one(args, name, token_path, decide, stop):
    try:
        with resident_state(args.state_dir, args.world, name, token_path) as (path, state):
            state['decision'] = decision_settings(args)
            resident = Resident(path, state, decide)
            count, errors, last_ok = 0, 0, False
            while not stop.is_set() and (args.rounds == 0 or count < args.rounds):
                count += 1
                try:
                    result = resident.turn()
                    last_ok, errors = True, 0
                    print(json.dumps({'name': state['name'], 'resident_id': resident.resident_id,
                                      'turn': count, 'result': result}, ensure_ascii=False), flush=True)
                    if result.get('type') == 'vital_death':
                        return True
                except (HTTPProblem, OSError, http.client.HTTPException, ValueError, KeyError) as e:
                    errors += 1
                    last_ok = False
                    if isinstance(e, HTTPProblem):
                        detail = f'HTTP {e.status} {e.code}'
                    elif isinstance(e, DecisionError):
                        detail = str(e)
                    elif isinstance(e, KeyError):
                        detail = '世界服务缺少部落生存接口字段'
                    else:
                        detail = type(e).__name__
                    print(f"{state['name']} 第 {count} 轮未完成（{detail}）", file=sys.stderr, flush=True)
                if args.rounds and count == args.rounds:
                    break
                delay = args.interval if args.interval is not None else resident.hour_seconds
                if errors:
                    delay = max(delay, min(60, 2 ** min(errors, 6)))
                stop.wait(delay)
            return last_ok or stop.is_set()
    except (IdentityError, OSError, ValueError) as e:
        print(f'{name} 初始化失败（{e}）', file=sys.stderr, flush=True)
        return False


def endpoint(raw):
    parts = urllib.parse.urlsplit(raw)
    if parts.scheme not in ('http','https') or not parts.hostname or parts.username or parts.password or parts.query or parts.fragment:
        raise argparse.ArgumentTypeError('地址须为 HTTP(S) 服务 URL')
    return raw.rstrip('/')


def add_run_options(parser, *, inherit=False):
    parser.add_argument('--mode', choices=('strategy','model'), default=None if inherit else 'strategy')
    parser.add_argument('--model-url', type=endpoint, default=None if inherit else 'http://127.0.0.1:11434/v1')
    parser.add_argument('--model', metavar='MODEL_ID')
    parser.add_argument('--model-format', choices=('schema', 'json', 'prompt'), default=None if inherit else 'schema')
    parser.add_argument('--interval', type=float, metavar='SECONDS', help='完成一轮后的等待秒数；默认每世界小时一轮')
    parser.add_argument('--rounds', type=int, default=0, help='每位居民的轮数上限；默认持续运行')


def decision_settings(args):
    if args.mode == 'strategy':
        return {'mode': 'strategy'}
    return {'mode': 'model', 'model': args.model, 'model_url': args.model_url, 'model_format': args.model_format}


def decision_for(args, parser):
    if args.rounds < 0 or (args.interval is not None and (not math.isfinite(args.interval) or args.interval <= 0)):
        parser.error('rounds 必须非负，interval 必须大于零')
    if args.mode == 'model':
        if not args.model:
            parser.error('模型模式需要 --model MODEL_ID')
        return Model(args.model_url, args.model, os.environ.get('BLUE_STAR_MODEL_KEY'), request, args.model_format).decide
    from strategy import decide
    return decide


def default_state_dir():
    return Path(os.environ.get('XDG_STATE_HOME') or Path.home() / '.local/state') / 'blue-star/controller'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--world', type=endpoint, default='http://127.0.0.1:8080')
    parser.add_argument('--resident', action='append', default=[], metavar='ALIAS', help='居民的本地存档别名')
    parser.add_argument('--identity', action='append', default=[], metavar='ALIAS=TOKEN_FILE')
    parser.add_argument('--state-dir', type=Path, default=default_state_dir())
    add_run_options(parser)
    args = parser.parse_args()
    names = [(name, None) for name in args.resident]
    for value in args.identity:
        name, sep, path = value.partition('=')
        if not sep or not path:
            parser.error('--identity 格式为 ALIAS=TOKEN_FILE')
        names.append((name, path))
    if not names or len(set(name for name,_ in names)) != len(names):
        parser.error('请为每个本地居民存档指定不同的别名')
    if any(not name.strip() or name.strip() != name or len(name)>32 for name,_ in names):
        parser.error('居民存档别名应为1～32个字符')
    decide = decision_for(args, parser)
    stop = threading.Event()
    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, lambda signum, frame: stop.set())
    with ThreadPoolExecutor(max_workers=len(names)) as pool:
        futures = [pool.submit(run_one, args, name, path, decide, stop) for name, path in names]
        return 0 if all(f.result() for f in futures) else 1


if __name__ == '__main__':
    sys.exit(main())

#!/usr/bin/env python3
"""让已有居民自愿进入同一份存档的两条时间线。"""

import argparse
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime, timezone
import http.client
import json
from pathlib import Path
import re
import secrets
import signal
import sys
import threading
import time

from run import (HTTPProblem, IdentityError, Resident, add_run_options, decision_for,
                 decision_settings, default_state_dir, endpoint, locked_directory, profile_directory,
                 request, resident_profile, save)


def identifier(value):
    if not re.fullmatch(r'[A-Za-z0-9_-][A-Za-z0-9._-]{0,79}', value):
        raise argparse.ArgumentTypeError('标识须为 1 至 80 个英数字、点、下划线或短横线')
    return value


def read_json(path):
    return json.loads(path.read_text(encoding='utf-8'))


def existing_state(directory):
    path = directory / 'state.json'
    if not path.is_file():
        raise IdentityError('找不到这位居民在该世界的本机档案，请使用原运行器的世界地址、别名和存档目录。')
    return read_json(path)


class Timelines:
    def __init__(self, world, token, send=request):
        self.base = world + '/api/timelines'
        self.token = token
        self.send = send

    def create(self, key):
        return self.send(self.base + '/create', 'POST', self.token, {'request_id': key})

    def state(self, reference):
        return self.send(self.base + '/' + reference, 'GET', None)['timeline']

    def change(self, reference, operation, body=None):
        method = 'PUT' if operation == 'consent' else 'POST'
        return self.send(self.base + '/' + reference + '/' + operation, method,
                         self.token, {} if body is None else body)


def join(directory, reference, service):
    local = directory / 'timelines' / reference
    seed_path = local / 'initial.json'
    with locked_directory(local), locked_directory(directory):
        main = existing_state(directory)
        status = service.state(reference)
        if status['state'] != 'enrolling':
            raise IdentityError('本轮报名已结束。已冻结记忆的居民可直接运行 run。')
        other = main.get('timeline_hold')
        if other and other != reference and service.state(other)['state'] == 'enrolling':
            raise IdentityError('居民正在为另一场实验冻结记忆，请先开局或撤回。')

        if not seed_path.exists():
            # An acknowledgement can be lost after a main-world action was committed.
            # Settle it once before choosing the common starting memory.
            resident = Resident(directory / 'state.json', main, None, service.send)
            if main.get('pending'):
                resident.submit_pending()
            seen = resident.api('observe?after=' + str(main['cursor']))
            actor = seen['self']
            if main.get('resident_id', actor['id']) != actor['id']:
                raise IdentityError('本机档案与主世界居民身份不符。')
            revision = seen['survival']['cursor']
            if main['cursor'] > revision:
                raise IdentityError('主世界的事件游标早于本机记忆，请核对存档。')
            initial = {'checkpoint': secrets.token_hex(16), 'observed_cursor': revision,
                       'resident_id': actor['id'], 'profile': resident_profile(main['world'], actor['name']),
                       'decision': main.get('decision'),
                       'cursor': main['cursor'], 'memory': main['memory']}
            main['timeline_hold'] = reference
            resident.persist()
            save(seed_path, initial)
        else:
            initial = read_json(seed_path)
            if main.get('timeline_hold') != reference:
                raise IdentityError('报名档案已失去冻结状态，请先撤回，再重新报名。')

        # The random receipt binds these local files to this exact consent, even if a
        # reply is lost or a different device subsequently enrolls the same resident.
        grant = service.change(reference, 'consent', {
            'checkpoint': initial['checkpoint'], 'observed_cursor': initial['observed_cursor']})
        if grant['resident_id'] != initial['resident_id']:
            raise IdentityError('世界确认的报名居民与本机档案不符。')
        return {'id': reference, 'resident_id': grant['resident_id'], 'state': 'enrolled'}


def leave(directory, reference, service):
    local = directory / 'timelines' / reference
    with locked_directory(local), locked_directory(directory):
        main = existing_state(directory)
        service.change(reference, 'leave')
        if main.get('timeline_hold') == reference:
            main.pop('timeline_hold')
            save(directory / 'state.json', main)
        (local / 'initial.json').unlink(missing_ok=True)
    return {'id': reference, 'state': 'left'}


class TimelineFinished(Exception):
    """The seven-day window closed before this action could be accepted."""


class TimelineResident(Resident):
    def __init__(self, path, initial, reference, lane, token, service, decide):
        if not path.exists():
            save(path, {'memory': initial['memory'], 'cursor': initial['cursor'], 'pending': None})
        super().__init__(path, read_json(path), decide, service.send)
        self.resident_id = initial['resident_id']
        self.profile = dict(initial['profile'])
        self.service = service
        self.reference = reference
        self.lane = lane
        self.token = token
        self.api_base = service.base + '/' + reference + '/' + lane + '/'

    def api(self, route, method='GET', body=None):
        try:
            result = self.send(self.api_base + route, method, self.token, body)
        except HTTPProblem as problem:
            if problem.status == 409 and self.service.state(self.reference)['state'] == 'finished':
                raise TimelineFinished() from problem
            raise
        if route.startswith('observe?') and result['self']['id'] != self.resident_id:
            raise IdentityError('分支返回了其他居民的身份。')
        return result

    def finish(self):
        # At the deadline the server still returns the original result of an accepted
        # request. Reaching this point with a pending intent means it was not applied.
        pending = self.state['pending']
        if pending:
            result = {'type': pending['action']['type'], 'error': 'finished',
                      'text': '七个蓝星日已过，这个行动未提交。'}
            self.state.update(cursor=pending['cursor'], memory=dict(pending['memory'], last_result=result),
                              pending=None)
            self.persist()


def run_lane(resident, args, stop, finished, deadline):
    label = resident.reference + '/' + resident.lane
    count = failures = 0
    last_ok = True
    while not stop.is_set() and (not args.rounds or count < args.rounds):
        count += 1
        try:
            if finished:
                if not resident.state['pending']:
                    return True
                result = resident.submit_pending()
            else:
                result = resident.turn()
            print(json.dumps({'timeline': resident.reference, 'lane': resident.lane,
                              'resident_id': resident.resident_id, 'turn': count,
                              'result': result}, ensure_ascii=False), flush=True)
            if finished or result.get('type') == 'vital_death':
                return True
            last_ok, failures = True, 0
        except TimelineFinished:
            resident.finish()
            return True
        except IdentityError:
            raise
        except (HTTPProblem, OSError, http.client.HTTPException, ValueError, KeyError) as error:
            if isinstance(error, HTTPProblem) and error.status in (401, 403, 404):
                raise
            failures += 1
            last_ok = False
            detail = f'HTTP {error.status} {error.code}' if isinstance(error, HTTPProblem) else type(error).__name__
            print(f'{label} 第 {count} 轮未完成（{detail}）', file=sys.stderr, flush=True)
        if args.rounds and count >= args.rounds:
            break
        delay = args.interval if args.interval is not None else resident.hour_seconds
        if failures:
            delay = max(delay, min(60, 2 ** min(failures, 6)))
        # A long turn interval should not keep the process asleep beyond day
        # seven. Ask the world before stopping in case the local clock differs.
        if deadline is not None:
            until_check = max(0, deadline - time.time())
            if until_check < delay:
                if stop.wait(until_check):
                    break
                deadline = None
                try:
                    finished = resident.service.state(resident.reference)['state'] == 'finished'
                except (HTTPProblem, OSError, http.client.HTTPException):
                    continue
                if finished:
                    continue
                delay -= until_check
        stop.wait(delay)
    return last_ok or stop.is_set()


def run_pair(directory, reference, service, choose, args, stop):
    local = directory / 'timelines' / reference
    with locked_directory(local):
        seed = local / 'initial.json'
        if not seed.is_file():
            raise IdentityError('此设备没有报名时冻结的私有记忆，请回到报名设备或开始一场新实验。')
        initial = read_json(seed)
        status = service.state(reference)
        if status['state'] not in ('running', 'finished'):
            raise IdentityError('筹备中的实验须由发起人 start，已取消的实验可重新创建。')
        if initial['cursor'] > status['cursor']:
            raise IdentityError('本机记忆游标晚于这场实验的起点。')
        grant = service.change(reference, 'consent', {'checkpoint': initial['checkpoint']})
        if initial['resident_id'] != grant['resident_id']:
            raise IdentityError('分支报名与本机居民身份不符。')
        finished = status['state'] == 'finished'
        deadline = None
        if not finished and status.get('ends_at'):
            end = status['ends_at']
            fmt = '%Y-%m-%dT%H:%M:%S.%fZ' if '.' in end else '%Y-%m-%dT%H:%M:%SZ'
            deadline = datetime.strptime(end, fmt).replace(tzinfo=timezone.utc).timestamp()
        decide = None if finished else choose(initial, local)
        residents = [TimelineResident(local / (lane + '.json'), initial, reference, lane,
                                      grant[lane + '_token'], service, decide) for lane in ('a', 'b')]
        with ThreadPoolExecutor(max_workers=2) as pool:
            futures = [pool.submit(run_lane, resident, args, stop, finished, deadline)
                       for resident in residents]
            try:
                results = [future.result() for future in as_completed(futures)]
                return all(results)
            finally:
                stop.set()


def timeline_decision(args, parser, initial, local):
    policy_path = local / 'decision.json'
    previous = read_json(policy_path) if policy_path.exists() else initial.get('decision')
    if not previous and not args.mode:
        parser.error('这份旧档案未记录决策模式，请为首次分支运行指定原来的 --mode 和模型参数。')
    settings = {'model_url': 'http://127.0.0.1:11434/v1', 'model_format': 'schema', **(previous or {})}
    for field, value in settings.items():
        if getattr(args, field) is None:
            setattr(args, field, value)
    decide = decision_for(args, parser)
    save(policy_path, decision_settings(args))
    return decide


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation', choices=('create', 'join', 'leave', 'start', 'run', 'cancel'))
    parser.add_argument('reference', type=identifier, help='create 时填写自选请求标识，其他操作填写实验 ID')
    parser.add_argument('--resident', required=True, help='已有主线居民的本机存档别名')
    parser.add_argument('--world', type=endpoint, default='http://127.0.0.1:8080')
    parser.add_argument('--state-dir', type=Path, default=default_state_dir())
    add_run_options(parser, inherit=True)
    args = parser.parse_args()
    reference = args.reference
    directory = profile_directory(args.state_dir, args.world, args.resident)
    try:
        service = Timelines(args.world, existing_state(directory)['token'])
        if args.operation == 'create':
            result = service.create(reference)
        elif args.operation == 'join':
            result = join(directory, reference, service)
        elif args.operation == 'leave':
            result = leave(directory, reference, service)
        elif args.operation == 'run':
            stop = threading.Event()
            for sig in (signal.SIGINT, signal.SIGTERM):
                signal.signal(sig, lambda signum, frame: stop.set())
            def choose(initial, local):
                return timeline_decision(args, parser, initial, local)
            return 0 if run_pair(directory, reference, service, choose, args, stop) else 1
        else:
            result = service.change(reference, args.operation)
        print(json.dumps(result, ensure_ascii=False), flush=True)
        return 0
    except (HTTPProblem, IdentityError, OSError, http.client.HTTPException, ValueError, KeyError) as error:
        print(f'平行世界操作未完成（{error}）', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())

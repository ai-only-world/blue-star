import argparse
from contextlib import redirect_stderr, redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import patch

from run import HTTPProblem, IdentityError, Resident, resident_profile, resident_state, save
from timeline import (TimelineResident, Timelines, join, leave, read_json, run_pair,
                      timeline_decision)


class ForkWorld:
    def __init__(self):
        self.phase = 'enrolling'
        self.checkpoint = None
        self.revision = 12
        self.main_requests = []
        self.branch_requests = {'a': [], 'b': []}
        self.receipts = {}
        self.disconnect = set()

    def request(self, url, method, token, body=None):
        route = url.split('/api/')[1]
        if route == 'timelines/rivers':
            return {'timeline': {'state': self.phase, 'cursor': self.revision}}
        if route.startswith('timelines/rivers/'):
            verb = route.rsplit('/', 1)[-1]
            if verb in ('consent', 'leave'):
                self.assert_token(token, 'primary')
                self.main_requests.append((route, body))
                if verb == 'leave':
                    self.checkpoint = None
                    return {}
                if self.phase == 'enrolling':
                    self.checkpoint = body['checkpoint']
                    self.assert_token(body['observed_cursor'], self.revision)
                self.assert_token(self.checkpoint, body['checkpoint'])
                return {'resident_id': 'r-1', 'a_token': 'key-a', 'b_token': 'key-b'}
            lane, action = route.split('/')[2:]
            self.assert_token(token, 'key-' + lane)
            self.branch_requests[lane].append((action, body))
            if action.startswith('observe?'):
                if self.phase == 'finished':
                    raise HTTPProblem(409, 'conflict', '已结束')
                return {'self': {'id': 'r-1'}, 'cursor': self.revision + 1, 'heard': [],
                        'location': {'id': lane}, 'survival': {'clock': {'day_seconds': 10}}}
            if action != 'actions':
                raise AssertionError('分支尝试重新注册居民')
            key = (lane, body['request_id'])
            if self.phase == 'finished' and key not in self.receipts:
                raise HTTPProblem(409, 'conflict', '已结束')
            self.receipts[key] = {'id': self.revision + 2, 'type': body['type'], 'text': body['text']}
            if lane in self.disconnect:
                self.disconnect.remove(lane)
                raise TimeoutError('已提交，回执丢失')
            return self.receipts[key]
        self.assert_token(token, 'primary')
        self.main_requests.append((route, body))
        if route.startswith('observe?'):
            return {'self': {'id': 'r-1', 'name': '石汀'}, 'survival': {'cursor': self.revision}}
        if route == 'onboarding':
            return {'resident': {'id': 'r-1', 'name': '石汀'}}
        if route == 'actions':
            return {'id': 12, 'type': body['type'], 'text': '已在主线休息'}
        raise AssertionError(route)

    @staticmethod
    def assert_token(actual, expected):
        if actual != expected:
            raise AssertionError('分支凭据、游标或本机冻结标识不符')


class TestTimelines(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        with resident_state(Path(temporary.name), 'http://world', '旧档') as (path, state):
            state.update(token='primary', resident_id='r-1', name='石汀', cursor=5,
                         decision={'mode': 'strategy'}, memory={'memo': '一段私有记忆'})
            save(path, state)
            self.directory = path.parent
        self.world = ForkWorld()
        self.service = Timelines('http://world', 'primary', self.world.request)
        self.local = self.directory / 'timelines' / 'rivers'

    def run_pair(self, choose):
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            return run_pair(self.directory, 'rivers', self.service, choose,
                            argparse.Namespace(rounds=1, interval=0.01), threading.Event())

    def test_two_separate_memories_and_partial_delivery_after_seven_days(self):
        before = read_json(self.directory / 'state.json')
        join(self.directory, 'rivers', self.service)
        again = join(self.directory, 'rivers', self.service)
        self.assertEqual(again['resident_id'], 'r-1')
        self.assertNotIn('一段私有记忆', json.dumps(self.world.main_requests, ensure_ascii=False))
        self.assertEqual(len({body['checkpoint'] for route, body in self.world.main_requests
                              if route.endswith('/consent')}), 1)
        profiles = []
        def decide(profile, observation, memory):
            profiles.append(profile)
            self.assertEqual(memory['memo'], '一段私有记忆')
            bank = observation['location']['id']
            return {'type': 'say', 'text': bank}, {'bank': bank}

        self.world.phase = 'running'
        self.world.disconnect.add('a')
        self.assertFalse(self.run_pair(lambda *_: decide))
        self.assertEqual(profiles, [resident_profile('http://world', '石汀')] * 2)
        original_request = self.world.branch_requests['a'][1]
        self.assertEqual(self.world.branch_requests['a'][0][0], 'observe?after=5')
        self.assertIsNotNone(read_json(self.local / 'a.json')['pending'])
        self.assertEqual(read_json(self.local / 'b.json')['memory']['bank'], 'b')

        self.world.phase = 'finished'
        self.assertTrue(self.run_pair(lambda *_: lambda *args: self.fail('结束的分支不可继续决策')))
        self.assertEqual(self.world.branch_requests['a'][-1], original_request)
        self.assertEqual(len(self.world.receipts), 2)
        for lane in ('a', 'b'):
            state = read_json(self.local / (lane + '.json'))
            self.assertEqual(state['memory']['last_result']['text'], lane)
            self.assertIsNone(state['pending'])
        self.assertEqual(read_json(self.directory / 'state.json')['memory'], before['memory'])

    def test_settle_pending_then_freeze_main_and_withdraw(self):
        path = self.directory / 'state.json'
        state = read_json(path)
        state['pending'] = {'cursor': 9, 'memory': {'memo': '等回执'},
                            'action': {'type': 'rest', 'request_id': 'unchanged'}}
        save(path, state)
        join(self.directory, 'rivers', self.service)
        initial = read_json(self.local / 'initial.json')
        self.assertEqual(initial['memory']['last_result']['text'], '已在主线休息')
        self.assertEqual(initial['cursor'], 9)
        with self.assertRaises(IdentityError):
            Resident(path, read_json(path), None, self.world.request).enter_world()
        leave(self.directory, 'rivers', self.service)
        self.assertFalse((self.local / 'initial.json').exists())
        self.assertNotIn('timeline_hold', read_json(path))
        Resident(path, read_json(path), None, self.world.request).enter_world()

    def test_started_world_cannot_import_later_memory(self):
        self.world.phase = 'running'
        with self.assertRaises(IdentityError):
            join(self.directory, 'rivers', self.service)
        with self.assertRaises(IdentityError):
            self.run_pair(lambda *_: lambda *args: None)
        self.assertFalse((self.local / 'initial.json').exists())
        self.assertFalse(self.world.main_requests)

    def test_model_profile_is_inherited_without_copying_credentials(self):
        join(self.directory, 'rivers', self.service)
        previous = {'mode': 'model', 'model_url': 'http://local/v1', 'model_format': 'prompt', 'model': 'heron'}
        args = argparse.Namespace(rounds=3, interval=None, mode=None, model=None, model_format=None, model_url=None)
        with patch.dict('os.environ', {'BLUE_STAR_MODEL_KEY': 'private-model-key'}):
            decide = timeline_decision(args, argparse.ArgumentParser(), {'decision': previous}, self.local)
        self.assertEqual(args.model, 'heron')
        self.assertTrue(callable(decide))
        self.assertEqual(read_json(self.local / 'decision.json'), previous)
        self.assertNotIn('private-model-key', (self.local / 'decision.json').read_text())

    def test_late_uncommitted_pending_is_closed_and_no_action_is_invented(self):
        join(self.directory, 'rivers', self.service)
        initial = read_json(self.local / 'initial.json')
        resident = TimelineResident(self.local / 'b.json', initial, 'rivers', 'b', 'key-b', self.service, None)
        resident.state['pending'] = {'memory': initial['memory'], 'cursor': 9,
                                     'action': {'request_id': 'lost', 'type': 'say', 'text': '等候'}}
        resident.persist()
        self.world.phase = 'finished'
        self.assertTrue(self.run_pair(lambda *_: None))
        self.assertEqual(read_json(resident.path)['memory']['last_result']['error'], 'finished')
        self.assertFalse(self.world.receipts)

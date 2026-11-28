import os
import json
from pathlib import Path
import stat
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer

from model import DecisionError, Model
from run import HTTPProblem, IdentityError, Resident, request, resident_state


class PrivateWorld:
    def __init__(self, offered='澄汀'):
        self.events, self.received, self.cursors = {}, [], []
        self.offered, self.resident = offered, None

    def request(self, url, method, token, body=None):
        if url.endswith('/api/onboarding'):
            return {'resident': self.resident, 'names': [] if self.resident else [self.offered]}
        if url.endswith('/api/resident'):
            if body['name'] != self.offered or self.resident:
                raise AssertionError('Unexpected registration')
            self.resident = {'id': 'r-1', 'name': self.offered, 'location_id': 'shoal'}
            return self.resident
        if '/api/observe?after=' in url:
            after = int(url.split('after=')[-1])
            self.cursors.append(after)
            return {'cursor': 11, 'heard': [{'id': i} for i in range(after+1, 12)],
                    'survival': {'clock': {'day_seconds': 24}}}
        if url.endswith('/api/actions'):
            key = body['request_id']
            self.received.append(body.copy())
            if key not in self.events:
                self.events[key] = {'id': len(self.events) + 1, 'type': body['type'], 'text': '完成'}
            return self.events[key]
        raise AssertionError(url)


class TestResident(unittest.TestCase):
    def test_lost_join_response_recovers_same_identity_under_local_alias(self):
        world = PrivateWorld()

        def interrupted(*args):
            response = world.request(*args)
            if args[0].endswith('/api/resident'):
                raise TimeoutError('join response lost')
            return response

        with tempfile.TemporaryDirectory() as tmp:
            args = (Path(tmp), 'http://world', '我的存档')
            with resident_state(*args) as (path, state):
                with self.assertRaises(TimeoutError):
                    Resident(path, state, None, interrupted).enter_world()
            with resident_state(*args) as (path, state):
                resident = Resident(path, state, None, world.request)
                resident.enter_world()
                self.assertEqual(state['name'], world.offered)
                self.assertEqual(state['resident_id'], 'r-1')
                self.assertEqual(resident.profile['name'], world.offered)
                world.resident = None
                with self.assertRaises(IdentityError):
                    Resident(path, state, None, world.request).enter_world()

    def test_taken_name_refreshes_candidates(self):
        world = PrivateWorld()
        def contested(url, method, token, body=None):
            if url.endswith('/api/resident') and body['name'] == '澄汀':
                world.offered = '山禾'
                raise HTTPProblem(409, 'conflict', '名字已被占用')
            return world.request(url, method, token, body)

        with tempfile.TemporaryDirectory() as tmp:
            with resident_state(Path(tmp), 'http://world', '存档') as (path, state):
                Resident(path, state, None, contested).enter_world()
                self.assertEqual(state['name'], '山禾')

    def test_crash_after_commit_reuses_original_request_and_preserves_unheard_cursor(self):
        world = PrivateWorld()
        calls = []

        def decide(profile, observation, memory):
            calls.append(len(observation['heard']))
            return {'type': 'rest'}, {'heard_ids': [x['id'] for x in observation['heard']]}

        def flaky(*args):
            event = world.request(*args)
            if args[0].endswith('/api/actions'):
                raise TimeoutError('connection closed after server committed')
            return event

        with tempfile.TemporaryDirectory() as tmp:
            args = (Path(tmp), 'http://world', '一')
            with resident_state(*args) as (path, state):
                first = Resident(path, state, decide, flaky)
                self.assertRaises(TimeoutError, first.turn)
                self.assertEqual(json.loads(path.read_text())['cursor'], 0)
                if os.name != 'nt':
                    self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            with resident_state(*args) as (path, state):
                second = Resident(path, state, decide, world.request)
                second.turn()
                self.assertEqual(calls, [8])
                self.assertEqual(state['memory']['heard_ids'], list(range(1, 9)))
                self.assertEqual(state['cursor'], 8)
                self.assertEqual(len(world.events), 1)
                self.assertEqual(world.received[0], world.received[1])
                second.turn()
                self.assertEqual(calls, [8, 3])
                self.assertEqual(world.cursors, [0, 8])
                self.assertEqual(state['cursor'], 11)

    def test_rule_conflict_becomes_feedback_and_does_not_replay_as_unknown(self):
        world = PrivateWorld()

        def rejected(*args):
            if args[0].endswith('/api/actions'):
                raise HTTPProblem(409, 'conflict', '这里已经没有浆果')
            return world.request(*args)

        with tempfile.TemporaryDirectory() as tmp:
            with resident_state(Path(tmp), 'http://world', '二') as (path, state):
                resident = Resident(path, state, lambda *_: ({'type':'gather','target':'berries'}, {}), rejected)
                self.assertEqual(resident.turn()['error'], 'conflict')
                saved = json.loads(path.read_text())
                self.assertIsNone(saved['pending'])
                self.assertEqual(saved['memory']['last_result']['text'], '这里已经没有浆果')

    def test_independent_private_identities_retain_their_own_decision_and_memory(self):
        with tempfile.TemporaryDirectory() as tmp:
            for name in ('一','二'):
                with resident_state(Path(tmp), 'http://world', name) as (path, state):
                    resident = Resident(path, state,
                        lambda p, o, m: ({'type':'say','text':p['name']}, {'journal': p['name']}),
                        PrivateWorld('汀' + name).request)
                    resident.turn()
            states = [json.loads(p.read_text()) for p in Path(tmp).rglob('state.json')]
            self.assertNotEqual(states[0]['token'], states[1]['token'])
            self.assertEqual({s['memory']['journal'] for s in states}, {'汀一','汀二'})


class TestModel(unittest.TestCase):
    def observation(self):
        return {'self': {'id': 'r-1'}, 'location': {'id': 'shoal', 'exits': ['river']},
                'items': [], 'inventory': [], 'nearby': [], 'survival': {'packs': [], 'camps': [],
                'sites': [{'location_id': 'shoal', 'resources': {}, 'water': True}],
                'bodies': [{'resident_id': 'r-1', 'hunger': 98, 'thirst': 100, 'energy': 100}],
                'tribes': [{'id': 't1', 'members': ['r-1'], 'agreements': []}]}}

    def test_preflight_rejects_unseen_targets_in_all_model_formats(self):
        sent = []

        def respond(url, method, key, body, timeout):
            sent.append(body)
            content = json.dumps({'action': {'type': 'move', 'target': 'unseen'}, 'memory': '远行'})
            return {'choices': [{'message': {'content': content}}]}

        for mode in ('schema', 'json', 'prompt'):
            model = Model('http://model/v1', 'test', None, respond, mode)
            with self.assertRaises(DecisionError):
                model.decide({'name': '一'}, self.observation(), {})
        self.assertEqual(len(sent), 3)
        self.assertEqual(sent[1]['response_format'], {'type': 'json_object'})
        self.assertNotIn('response_format', sent[2])

    def test_chat_completions_wire_and_structured_validation(self):
        received = []

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                received.append((self.path, self.headers.get('Authorization'),
                                 json.loads(self.rfile.read(int(self.headers['Content-Length'])))))
                decision = {'action': {'type': 'propose_rule', 'text': '远行的同伴可带走一筐浆果'},
                            'memory': '我想让远行人带上干粮。'}
                self.send_response(200)
                self.end_headers()
                self.wfile.write(json.dumps({'choices':[{'message':{'content':json.dumps(decision)}}]}).encode())

            def log_message(self, *args):
                pass
        with HTTPServer(('127.0.0.1', 0), Handler) as server:
            t = threading.Thread(target=server.handle_request)
            t.start()
            model = Model(f'http://127.0.0.1:{server.server_port}/v1', 'local-model', 'model-only', request)
            action, memory = model.decide({'name':'一','character':'abc'}, self.observation(), {})
            t.join(3)
        self.assertEqual(action['type'], 'propose_rule')
        self.assertIn('远行', memory['memo'])
        self.assertEqual(received[0][:2], ('/v1/chat/completions', 'Bearer model-only'))
        self.assertEqual(received[0][2]['model'], 'local-model')
        fmt = received[0][2]['response_format']
        self.assertEqual(fmt['type'], 'json_schema')
        self.assertTrue(fmt['json_schema']['strict'])
        context = json.loads(received[0][2]['messages'][1]['content'])
        self.assertEqual(context['observation']['self']['id'], 'r-1')
        self.assertEqual(context['我的现状'], '饥饿 98/100，口渴 100/100，体力 100/100。')
        self.assertIn('rest', context['choices'])
        self.assertEqual(context['当前身体行动的效果']['drink'], '口渴从 100 降至 45')
        self.assertIn('不会改善', context['当前身体行动的效果']['rest'])

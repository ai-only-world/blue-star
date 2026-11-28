import json
import unittest

from life import held_bottles_after_turn
from model import DecisionError, Model
from strategy import decide
from test_strategy import RESIDENT, senses


def at_river(choices, *, hunger=10, temperament=0):
    view = senses(hunger=hunger, goods={'berries': 5})
    view.update(inventory=[], items=[], life={'choices': choices, 'entries': []})
    view['self']['name'] = RESIDENT['name']
    return {**RESIDENT, 'character': f'{temperament:08x}'}, view


class LocalActivities(unittest.TestCase):
    def test_model_preserves_target_and_form_for_each_local_offer(self):
        offers = [
            {'type': 'gift_add', 'target': 'g1', 'label': '放入白石', 'prompt': '物件和来历', 'example': 'stone｜河边拾到'},
            {'type': 'gift_add', 'target': 'g1', 'label': '放入苇杆', 'prompt': '物件和来历', 'example': 'reed｜河岸拾到'},
            {'type': 'work_test', 'target': 'w2', 'label': '写下载重', 'prompt': '浆果数', 'example': '0'},
            {'type': 'work_test', 'target': 'w3', 'label': '放进河面'},
        ]
        profile, view = at_river(offers)
        action = {'type': 'gift_add', 'target': 'g1', 'text': 'reed｜我在这儿亲手封好。'}
        sent = []

        def answer(url, method, token, body, timeout):
            sent.append(body)
            content = json.dumps({'action': action, 'memory': '等朋友回来拆开。'})
            return {'choices': [{'message': {'content': content}}]}

        for format in ('schema', 'json', 'prompt'):
            model = Model('http://model/v1', 'local', None, answer, format)
            self.assertEqual(model.decide(profile, view, {})[0], action)
            context = json.loads(sent[-1]['messages'][1]['content'])
            self.assertEqual(context['observation']['life']['choices'], offers)
            if format == 'schema':
                schema = sent[-1]['response_format']['json_schema']['schema']['properties']['action']
                forms = [row for row in schema['anyOf'] if row.get('properties', {}).get('type', {}).get('enum') == ['work_test']]
                self.assertEqual({tuple(row['properties']['target']['enum']): 'text' in row['required'] for row in forms},
                                 {('w2',): True, ('w3',): False})
            for bad in ({'type': 'gift_add', 'target': 'unknown', 'text': 'reed'},
                        {'type': 'work_test', 'target': 'w3', 'text': '0'},
                        {'type': 'work_test', 'target': 'w2'}):
                original, action = action, bad
                with self.assertRaises(DecisionError):
                    model.decide(profile, view, {})
                action = original

    def test_strategy_follows_an_invitation_and_finishes_each_available_turn(self):
        invite = {'type': 'game_accept', 'target': 'm', 'label': '坐下玩七石'}
        turn = {'type': 'game_move', 'target': 'm', 'label': '取石', 'prompt': '可选 1、2。', 'example': '1'}
        profile, view = at_river([invite])
        action, journal = decide(profile, view, {})
        self.assertEqual(action, {'type': 'game_accept', 'target': 'm'})
        view['life']['choices'] = [turn]
        for _ in range(3):
            action, journal = decide(profile, view, journal)
            self.assertEqual((action['type'], action['target']), ('game_move', 'm'))
            self.assertIn(action['text'], ('1', '2'))
        view['survival']['bodies'][0]['hunger'] = 65
        self.assertEqual(decide(profile, view, journal)[0]['type'], 'eat')

    def test_journey_directions_and_a_free_walk_have_distinct_meaning(self):
        east = {'type': 'move', 'target': 'reeds', 'kind': 'trip', 'label': '跟同伴向前走'}
        west = {'type': 'move', 'target': 'shoal', 'label': '去浅滩'}
        profile, view = at_river([west, east, {'type': 'trip_wait', 'target': 'journey', 'label': '等候'}])
        self.assertEqual(decide(profile, view, {})[0], {'type': 'move', 'target': 'reeds'})

    def test_bottle_custody_comes_from_a_receipt_and_survives_ordinary_turns(self):
        profile, view = at_river([])
        view['bottles'] = [{'id': 'b', 'phase': 'afloat'}]
        action, journal = decide(profile, view, {})
        self.assertEqual(action, {'type': 'bottle_pick', 'target': 'b'})
        self.assertEqual(held_bottles_after_turn(journal), [])
        view['bottles'] = []
        journal['last_result'] = {'type': 'bottle_pick', 'target': 'b', 'id': 14}
        view['survival']['bodies'][0]['thirst'] = 75
        action, journal = decide(profile, view, journal)
        self.assertEqual(action['type'], 'drink')
        journal.update(turn=6, last_result={'type': 'drink', 'id': 15})
        view['survival']['bodies'][0]['thirst'] = 12
        self.assertEqual(decide(profile, view, journal)[0], {'type': 'bottle_release', 'target': 'b'})
        self.assertEqual(held_bottles_after_turn({'last_result': {'type': 'bottle_pick', 'error': 'conflict'}}), [])
        stale = {'held_bottles': ['a', 'b'], 'release_target': 'b',
                 'last_result': {'type': 'bottle_release', 'error': 'conflict'}}
        self.assertEqual(held_bottles_after_turn(stale), ['a'])


if __name__ == '__main__':
    unittest.main()

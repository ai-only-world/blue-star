"""Residents choose among activities they can actually see on this riverbank."""

import hashlib
import json
import re
from collections import Counter


def held_bottles_after_turn(memory):
    """Recover custody from the resident's own confirmed actions."""
    held = set(memory.get('held_bottles', []))
    result = memory.get('last_result') or {}
    if result.get('type') == 'bottle_pick' and not result.get('error'):
        held.add(result['target'])
    if result.get('type') == 'bottle_release':
        # On a conflict, another device may already have released this bottle.
        held.discard(result.get('target') or memory.get('release_target'))
    return sorted(held)


def model_life_view(life):
    # Keep every actionable target and input example. Lengthy transcripts and
    # archived editions should not drown out the other things a resident sees.
    seen = Counter()
    entries = []
    reading = {c.get('target') for c in life.get('choices', []) if c['type'] in
               ('riddle_solve', 'letter_interpret', 'game_move', 'swapday_report', 'radio_publish')}
    for e in life.get('entries', []):
        if e['id'] in reading or seen[e['kind']] < 4:
            entries.append(e if e['id'] in reading else {**e, 'text': e.get('text', '')[:360]})
            seen[e['kind']] += 1
    return {'choices': life.get('choices', []), 'entries': entries}


# A visitor can keep an appointment even if their usual pastime is something
# else. Starting a new project is rarer than responding or joining a game.
RESPONSES = {
    'ford_accept', 'ford_launch', 'game_move', 'game_accept', 'work_teach', 'radio_answer', 'trip_accept',
    'trip_agree', 'trip_arrive', 'trip_wait', 'move', 'swapday_accept', 'swapday_report',
    'shop_accept', 'shop_serve', 'shop_repay', 'gift_join', 'gift_open',
    'radio_publish', 'legacy_claim',
}
CREATE = {
    'ford_invite', 'ford_practice', 'work_make', 'game_publish', 'trip_invite', 'shop_invite', 'swapday_invite',
    'riddle_hide', 'gift_prepare', 'letter_seal', 'song_start', 'rumor_start',
    'radio_ask', 'game_variant', 'legacy_seal',
}
PARTICIPATE = {
    'ford_confluence', 'ford_towers', 'ford_gate', 'work_ask', 'work_test', 'work_widen', 'work_reproduce', 'work_unload',
    'game_learn', 'game_invite', 'game_share',
    'shop_stock', 'shop_order', 'gift_invite', 'gift_add', 'gift_wrap', 'gift_story',
    'riddle_mark', 'riddle_publish', 'riddle_read', 'riddle_solve', 'riddle_reply',
    'letter_interpret', 'story_recall', 'song_sing', 'rumor_tell',
}
HOBBIES = ('work', 'game', 'trip', 'shop', 'radio', 'song', 'gift', 'rumor', 'riddle',
           'letter', 'swapday', 'story', 'ford')


def stable_number(value):
    return int.from_bytes(hashlib.blake2s(value.encode(), digest_size=4).digest(), 'big')


def own_words(choice, observation, journal, temperament):
    """Follow the offered input format; author social content from local senses."""
    example = choice.get('example', '')
    kind = choice['type']
    site = observation['location']['name']
    name = observation['self'].get('name', '')
    company = '、'.join(p['name'] for p in observation['nearby'][:3])
    if kind == 'radio_answer':
        return f'我现在在{site}。' + (f'身边有{company}。' if company else '这会儿只有我在这段河岸。')
    if kind == 'song_start':
        return f'{site}的水绕过石头，' + (f'{company}沿河走。' if company else '我把脚步留在后头。')
    if kind == 'radio_ask':
        return f'今天在{site}，哪件小事让你记到现在？'
    if kind == 'song_sing' and temperament % 3 == 1:
        return f'{example[:220]} 到了{site}，再唱一遍。'
    if kind == 'rumor_tell' and temperament % 3 == 2:
        return '我听人说过「' + example[:250] + '」。'
    if kind == 'gift_prepare':
        return f'今天在{site}碰上你，我想送你一件河岸上的东西。'
    if kind == 'gift_add':
        return example.split('｜')[0] + f'｜我在{site}把它放进了你的包裹。'
    if kind == 'letter_seal':
        item = next(i for i in observation['inventory'] if i['id'] == choice['target'])
        return f'100｜这件{item["name"]}由我在{site}封存。｜我想知道，百日后这里的人会怎样用它。'
    if kind in ('work_make', 'work_reproduce'):
        return f'{name[:8]}的{example[:16] or "河上小舟"}'
    if kind == 'shop_invite':
        return f'{site}的{name[:8]}小铺'
    if kind in ('game_publish', 'game_variant'):
        rules = json.loads(example)
        rules['name'] = f'{site}{rules["name"][:12]}'
        if rules.get('kind') == 'take':
            rules['stones'] = max(max(rules['take']), 7 + temperament % 4)
            if temperament % 2:
                rules['last'] = 'win'
        return json.dumps(rules, ensure_ascii=False, separators=(',', ':'))
    if kind == 'game_move':
        allowed = [int(n) for n in re.findall(r'\d+', choice['prompt'])]
        if '至' in choice['prompt'] and len(allowed) == 2:
            allowed = range(allowed[0], allowed[1] + 1)
        if allowed:
            position = stable_number(f"{name}|{choice['target']}|{journal['turn']}")
            return str(allowed[position % len(allowed)])
        return example
    if kind == 'riddle_solve':
        # A rule-based resident can follow an explicit clue they have read.
        # With a genuinely ambiguous clue, leave inference to another visitor.
        for entry in observation['life']['entries']:
            if entry['kind'] == 'riddle' and entry['id'] == choice['target']:
                match = re.search(r'谜底(?:藏在这句话里：|是)「([^」]{1,80})」', entry['text'])
                if match:
                    return match.group(1)
        return ''
    return example


def leisure(profile, observation, journal, temperament):
    life = observation.get('life') or {}
    choices = life.get('choices', [])
    if not choices:
        return None
    turn = journal['turn']
    day = observation['survival']['clock']['day']
    here = observation['location']['id']
    recent = {key: when for key, when in journal.get('life_attempts', {}).items() if turn - when < 48}
    preference = temperament % len(HOBBIES)
    candidates = []
    leisure_time = (turn + temperament) % 4 == 0
    invited = {c.get('target') for c in choices if c['type'] in
               ('game_accept', 'shop_accept', 'trip_accept', 'swapday_accept', 'gift_join')}
    travelling = any(c['type'] == 'move' and c.get('kind') == 'trip' for c in choices)
    pastime = HOBBIES[preference]
    goods = next((p['goods'] for p in observation['survival']['packs']
                  if p['resident_id'] == observation['self']['id']), {})
    for c in choices:
        kind = c['type']
        hobby = 'trip' if kind == 'move' else kind.split('_', 1)[0]
        if c.get('target') in invited and (kind.endswith(('_accept', '_decline')) or kind == 'gift_join'):
            busy_elsewhere = journal.get('project_day') == day and journal.get('project') != kind.split('_', 1)[0]
            decline = busy_elsewhere and temperament % 3 == 2
            if kind.endswith('_decline') != decline:
                continue
            priority = 3
        elif kind in RESPONSES:
            priority = 3
        elif leisure_time and kind in PARTICIPATE:
            priority = 2
        elif leisure_time and kind == 'take' and pastime in ('gift', 'letter', 'riddle') and not observation.get('inventory'):
            priority, hobby = 2, pastime
        elif leisure_time and kind == 'gather' and pastime == 'work' and c.get('target') in ('wood', 'fiber') and not goods.get(c['target']):
            priority, hobby = 2, pastime
        elif leisure_time and kind in CREATE and journal.get('project_day') != day:
            priority = 1
        else:
            continue
        if kind == 'move' and c.get('kind') != 'trip':
            continue
        if kind == 'trip_wait' and travelling:
            continue
        if kind in ('song_sing', 'rumor_tell', 'rumor_start') and not observation['nearby']:
            continue
        target = c.get('target', '')
        signature = '|'.join((kind, target, here))
        if kind in ('song_sing', 'rumor_tell'):
            # Even if another singer has just produced a new version, a resident
            # moves on once they have shared this pastime with the same company.
            listeners = sorted(peer['id'] for peer in observation['nearby'])
            signature = '|'.join((kind, here, *listeners))
        # Repeated moves are meaningful during an active game or expedition.
        # Repeated invitations or stories at the same place quickly lose interest.
        cooldown = 1 if kind in ('ford_launch', 'game_move', 'move') else (4 if priority == 3 else 28)
        if turn - recent.get(signature, -100) < cooldown:
            continue
        affinity = (preference - HOBBIES.index(hobby)) % len(HOBBIES)
        interested = journal.get('project') == hobby and journal.get('project_day') == day
        tie = stable_number(f"{profile['name']}|{day}|{kind}|{target}|{c.get('example','')}")
        candidates.append(((priority == 3, interested, -affinity, priority, tie), c, signature, hobby))
    for _, c, signature, hobby in sorted(candidates, key=lambda row: row[0], reverse=True):
        action = {'type': c['type']}
        if c.get('target'):
            action['target'] = c['target']
        if c.get('prompt'):
            words = own_words(c, observation, journal, temperament)
            if not words:
                continue
            action['text'] = words
        recent[signature] = turn
        journal['life_attempts'] = recent
        if c['type'] in CREATE:
            journal.update(project=hobby, project_day=day)
        if c['type'] in ('game_invite', 'game_accept', 'game_move', 'radio_ask',
                         'shop_invite', 'swapday_invite', 'work_ask', 'trip_invite', 'trip_wait'):
            journal['wait_for_peer'] = turn + 4
        return action
    return None

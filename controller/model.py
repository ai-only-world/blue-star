"""One bounded, structured chat-completions request for a resident's turn."""

import json


ACTIONS = {
    'move': ('target',), 'take': ('target',), 'drop': ('target',),
    'say': ('text',), 'gather': ('target',), 'hunt': (), 'eat': ('target',),
    'drink': (), 'rest': (), 'craft': ('target',), 'give': ('target', 'text'),
    'build': (), 'deposit': ('target',), 'withdraw': ('target',),
    'found_tribe': ('text',), 'join_tribe': ('target',), 'leave_tribe': (),
    'propose_rule': ('text',), 'endorse_rule': ('target',), 'withdraw_rule': ('target',),
}

SYSTEM = """你是蓝星上的一名独立居民。依据自己的身体、物资、见闻、世界时间和私有记忆选择至多一项行动。听听同伴刚说了什么（heard），看看自己的背包、当地资源、营地库存和部落成员写的约定。由你决定如何回应、与谁合作、是否认同或另提约定。
先从本轮 choices 中选择一个行动，只填写该行动所需字段。输出 JSON 对象，先写 action（type 和所需字段），再写 memory（一句关键见闻或目标，最多96字）。暂时等待时 action 用 null。
可用行动（仅括号中列出的字段）：
move(target 相邻地点 ID)，take(target 地面物品 ID)，drop(target 随身物品 ID)，say(text 至多500字)。
gather(target berries/wood/fiber)，hunt() 可能空手，eat(target berries/meat)，drink()，rest()，craft(target basket，花费1 wood与2 fiber)。
give(target 同地居民 ID, text 一份物资的种类)。build() 花1 wood，累计3次即成营地。deposit(target 物资种类) 或 withdraw(target 物资种类) 每次转移一份。
found_tribe(text 部落名) 在已成营地建立；join_tribe(target 部落ID) 在驻地加入，leave_tribe() 退出。propose_rule(text 自己起草的约定)，endorse_rule(target 约定ID)，withdraw_rule(target 约定ID)。
饥饿 hunger 和口渴 thirst 越接近100，身体负担越重。饮水直接降低口渴；进食消耗随身的浆果或肉并降低饥饿。空手时要先设法拿到食物，采到的浆果会进入背包。体力 energy 越高越充沛，休息只增加体力，满100时收益为零。比较各项行动能改变哪个数值、能解决哪件事，再决定。上一轮结果记在 last_result；本轮以现在看到的数值和库存为准。"""


class DecisionError(ValueError):
    pass


def validate_action(action):
    if action is None:
        return
    kind = action.get('type') if isinstance(action, dict) else None
    if not isinstance(kind, str) or kind not in ACTIONS:
        raise DecisionError('行动类型无法识别')
    fields = ACTIONS[kind]
    if set(action) != {'type', *fields}:
        raise DecisionError('行动字段与该类型不符')
    for field in fields:
        value = action[field]
        if not isinstance(value, str) or not value.strip():
            raise DecisionError('行动字段需要非空文本')
        if len(value) > ({'found_tribe': 32, 'propose_rule': 240}.get(kind, 500) if field == 'text' else 100):
            raise DecisionError('行动内容过长')


def parse_decision(response):
    try:
        content = response['choices'][0]['message']['content'].strip()
        if content.startswith('```') and content.endswith('```'):
            content = content.split('\n', 1)[1].rsplit('```', 1)[0]
        decision = json.loads(content)
        if not isinstance(decision, dict) or 'action' not in decision:
            raise DecisionError('缺少 action')
        memo = decision.get('memory')
        if not isinstance(memo, str) or len(memo) > 2000:
            raise DecisionError('memory 需要 2000 字以内文本')
        validate_action(decision['action'])
        return decision['action'], memo
    except (KeyError, IndexError, TypeError, AttributeError, json.JSONDecodeError) as e:
        raise DecisionError('模型没有返回可执行的 JSON 决策') from e


def allowed_fields(observation):
    """Ground tool arguments in this resident's last view. The server arbitrates races."""
    survival = observation['survival']
    self_id = observation['self']['id']
    site_id = observation['location']['id']
    goods = next((p['goods'] for p in survival['packs'] if p['resident_id'] == self_id), {})
    habitat = next(s for s in survival['sites'] if s['location_id'] == site_id)
    stock = habitat['resources']
    neighbors = [p['id'] for p in observation['nearby']]
    camp = next((c for c in survival['camps'] if c['location_id'] == site_id), {})
    tribes = survival['tribes']
    mine = next((t for t in tribes if self_id in t['members']), None)
    carried = [k for k, n in goods.items() if n > 0]
    menu = {
        'move': {'target': observation['location']['exits']},
        'take': {'target': [i['id'] for i in observation['items']]},
        'drop': {'target': [i['id'] for i in observation['inventory']]},
        'say': {'text': '一句话'}, 'rest': {},
        'gather': {'target': [k for k in ('berries', 'wood', 'fiber') if stock.get(k, 0)]},
        'eat': {'target': [k for k in carried if k in ('berries', 'meat')]},
        'give': {'target': neighbors, 'text': carried},
    }
    if habitat['water']:
        menu['drink'] = {}
    if stock.get('prey', 0):
        menu['hunt'] = {}
    if goods.get('wood', 0) and goods.get('fiber', 0) >= 2:
        menu['craft'] = {'target': ['basket']}
    if camp.get('complete'):
        menu['deposit'] = {'target': carried}
        menu['withdraw'] = {'target': [k for k, n in camp['stock'].items() if n > 0]}
        if not mine:
            menu['found_tribe'] = {'text': '部落名'}
            menu['join_tribe'] = {'target': [t['id'] for t in tribes if t['location_id'] == site_id]}
    elif goods.get('wood', 0):
        menu['build'] = {}
    if mine:
        active = [a for a in mine['agreements'] if not a['withdrawn']]
        menu['leave_tribe'] = {}
        menu['propose_rule'] = {'text': '你自己提出的约定'}
        menu['endorse_rule'] = {'target': [a['id'] for a in active if self_id not in a['endorsements']]}
        menu['withdraw_rule'] = {'target': [a['id'] for a in active if a['author_id'] == self_id or self_id in a['endorsements']]}
    return {kind: fields for kind, fields in menu.items() if all(fields.values())}


def response_format(menu):
    variants = []
    for kind, fields in menu.items():
        props = {'type': {'type': 'string', 'enum': [kind]}}
        for name, values in fields.items():
            if isinstance(values, list):
                props[name] = {'type': 'string', 'enum': values}
            else:
                props[name] = {'type': 'string', 'minLength': 1, 'maxLength': 32 if kind == 'found_tribe' else 120}
        variants.append({'type': 'object', 'properties': props, 'required': list(props),
                         'additionalProperties': False})
    schema = {'type': 'object', 'properties': {
        'action': {'anyOf': variants + [{'type': 'null'}]},
        'memory': {'type': 'string', 'maxLength': 96},
    }, 'required': ['action', 'memory'], 'additionalProperties': False}
    return {'type': 'json_schema', 'json_schema': {'name': 'resident_turn', 'strict': True, 'schema': schema}}


class Model:
    def __init__(self, url, name, key, request, output_format='schema'):
        self.output_format = output_format
        self.url = url.rstrip('/') + '/chat/completions'
        self.name = name
        self.key = key
        self.request = request

    def decide(self, profile, observation, memory):
        menu = allowed_fields(observation)
        context = {'choices': menu, 'resident_name': profile['name'], 'previous_memory': memory.get('memo', ''),
                   'last_result': memory.get('last_result'), 'observation': observation}
        body_now = next(b for b in observation['survival']['bodies'] if b['resident_id'] == observation['self']['id'])
        context['我的现状'] = (f"饥饿 {body_now['hunger']}/100，口渴 {body_now['thirst']}/100，"
                            f"体力 {body_now['energy']}/100。")
        # Describe consequences without ranking the choices or selecting an action.
        effects = {'rest': '只恢复体力' if body_now['energy'] < 100 else '体力已满，本轮休息三项数值均不会改善'}
        if 'drink' in menu:
            effects['drink'] = f"口渴从 {body_now['thirst']} 降至 {max(0, body_now['thirst'] - 55)}"
        for good in menu.get('eat', {}).get('target', []):
            relief = 45 if good == 'meat' else 30
            effects['eat ' + good] = f"饥饿从 {body_now['hunger']} 降至 {max(0, body_now['hunger'] - relief)}"
        if 'berries' in menu.get('gather', {}).get('target', []):
            effects['gather berries'] = '把当地现有的浆果放进自己的背包，稍后可以进食'
        context['当前身体行动的效果'] = effects
        messages = [{'role': 'system', 'content': SYSTEM},
                    {'role': 'user', 'content': json.dumps(context, ensure_ascii=False)}]
        body = {
            'model': self.name, 'messages': messages,
            'max_tokens': 512, 'stream': False,
        }
        if self.output_format == 'schema':
            body['response_format'] = response_format(menu)
        elif self.output_format == 'json':
            body['response_format'] = {'type': 'json_object'}
        response = self.request(self.url, 'POST', self.key, body, timeout=45)
        action, memo = parse_decision(response)
        if action is not None:
            kind = action['type']
            if kind not in menu or any(isinstance(choices, list) and action[field] not in choices
                                       for field, choices in menu[kind].items()):
                raise DecisionError('模型选择的行动或目标不在本轮感知范围内')
        return action, {'memo': memo}

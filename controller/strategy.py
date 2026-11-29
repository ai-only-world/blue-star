"""A model-free resident. Decisions use only this resident's senses and journal."""

from collections import deque
from life import held_bottles_after_turn, leisure


def first_step(here, atlas, destination):
    """Find a route through remembered paths; the last step may be unexplored."""
    todo = deque([(here, None)])
    seen = {here}
    while todo:
        site, step = todo.popleft()
        if site == destination:
            return step
        for neighbor in atlas.get(site, {}).get("exits", []):
            if neighbor not in seen:
                seen.add(neighbor)
                todo.append((neighbor, step or neighbor))
    return None


def explore(here, atlas, temperament):
    places = {dest for place in atlas.values() for dest in place["exits"]}
    options = sorted(places - {here}, reverse=bool(temperament % 2))
    options.sort(key=lambda site: atlas.get(site, {}).get("seen", -1))
    for site in options:
        step = first_step(here, atlas, site)
        if step:
            return {"type": "move", "target": step}
    return None


def decide(profile, observation, memory):
    """Return one intent (or wait) and private memory to persist with that intent."""
    name = profile["name"]
    temperament = int(profile["character"][:8], 16)
    self_id = observation["self"]["id"]
    survival = observation["survival"]
    body = next(b for b in survival["bodies"] if b["resident_id"] == self_id)
    goods = next((p["goods"] for p in survival["packs"] if p["resident_id"] == self_id), {})
    location = observation["location"]
    here = location["id"]
    site = next(s for s in survival["sites"] if s["location_id"] == here)
    resources = site["resources"]
    camp = next((c for c in survival["camps"] if c["location_id"] == here), {})
    stock = camp.get("stock", {})
    group = next((t for t in survival["tribes"] if self_id in t["members"]), None)
    neighbors = {r["id"]: r for r in observation["nearby"]}
    day = survival["clock"]["day"]

    turn = memory.get("turn", 0) + 1
    atlas = dict(memory.get("atlas", {}))
    remembered = atlas.get(here, {})
    atlas[here] = {
        "name": location["name"], "exits": location["exits"], "seen": turn,
        "food": resources.get("berries", 0) + resources.get("prey", 0),
        "wood": resources.get("wood", 0), "water": site["water"],
        "camp": bool(camp), "contacts": max(len(neighbors), remembered.get("contacts", 0)),
    }
    met = dict(memory.get("met", {}))
    journal = {**memory, "turn": turn, "atlas": atlas, "met": met}
    held = held_bottles_after_turn(memory)
    journal.pop('release_target', None)
    if held:
        journal['held_bottles'] = held
    else:
        journal.pop('held_bottles', None)
    requests = {
        peer: since for peer, since in memory.get("requests", {}).items()
        if peer in neighbors and turn - since <= 6
    }
    for event in observation["heard"]:
        peer = event["actor_id"]
        if peer in neighbors and any(term in event["text"] for term in ("饿了", "给我食物", "缺口粮")):
            requests[peer] = turn
    journal["requests"] = requests
    food = goods.get("berries", 0) + goods.get("meat", 0)
    reserve = 1 + temperament % 3
    carries_food = "berries" if goods.get("berries", 0) else "meat"

    def do(kind, target=None, text=None):
        action = {"type": kind}
        if target:
            action["target"] = target
        if text:
            action["text"] = text
        return action, journal

    if body["thirst"] >= 43 and site["water"]:
        return do("drink")
    if body["hunger"] >= 39 and food:
        return do("eat", carries_food)
    # Use a real portion from our pack when we can help a neighbour.
    if body["hunger"] < 70 and body["thirst"] < 70:
        aid = next((c for c in observation.get("life", {}).get("choices", [])
                    if c["type"] in ("vital_water", "vital_berries", "vital_meat")), None)
        if aid:
            return do(aid["type"], aid["target"])
    if body["energy"] <= 23:
        return do("rest")

    if food < reserve or (body["hunger"] >= 39 and not food):
        if not food and body["hunger"] >= 39 and camp.get("complete"):
            for good in ("berries", "meat"):
                if stock.get(good, 0):
                    return do("withdraw", good)
        berries = resources.get("berries", 0)
        hunts = resources.get("prey", 0) and body["energy"] >= 32
        if hunts and (not berries or (temperament + turn) % 4 == 0):
            return do("hunt")
        if berries:
            return do("gather", "berries")
        if body["hunger"] >= 39:
            if neighbors and turn - journal.get("last_food_call", -10) >= 6:
                journal["last_food_call"] = turn
                return do("say", text="我缺口粮。附近有人还有吃的吗？")
            known_food = sorted(
                (place for place in atlas if place != here and atlas[place]["food"]),
                key=lambda place: atlas[place]["seen"], reverse=True,
            )
            for place in known_food:
                step = first_step(here, atlas, place)
                if step:
                    return do("move", step)
            return explore(here, atlas, temperament), journal

    # A request for help is heard at a particular place. Only the resident's
    # individual reserve and what it can actually see influence its response.
    if requests and food > reserve and temperament % 4 != 3:
        peer = next(iter(requests))
        del requests[peer]
        return do("give", peer, carries_food)
    for peer_id, person in neighbors.items():
        if peer_id not in met:
            met[peer_id] = {"name": person["name"], "place": here, "day": day}
            return do("say", text=f'{person["name"]}，我叫{name}。我在{location["name"]}看到了你。')

    # A found bottle can cross the next stretch with its finder. Only the
    # pickup receipt gives this resident reason to believe it is holding one.
    if held and (here != journal.get('bottle_bank') or turn >= journal.get('release_turn', 0)):
        journal['release_target'] = held[0]
        return do('bottle_release', held[0])
    for bottle in observation.get('bottles', []):
        if not held and bottle['id'] != journal.get('last_bottle') and temperament % 4 != 3:
            journal.update(last_bottle=bottle['id'], bottle_bank=here, release_turn=turn + 4)
            return do('bottle_pick', bottle['id'])

    if food >= reserve:
        activity = leisure(profile, observation, journal, temperament)
        if activity or turn <= journal.get('wait_for_peer', 0):
            return activity, journal

    tribes_here = [t for t in survival["tribes"] if t["location_id"] == here]
    if group:
        home = group["location_id"]
        # A solitary founder may settle with people encountered elsewhere.
        # The destination is remembered so the next decision can join locally.
        company = any(neighbors.keys() & set(t["members"]) for t in tribes_here)
        if here != home and len(group["members"]) == 1 and camp.get("complete") and company:
            journal["home"] = here
            return do("leave_tribe")
    else:
        home = journal.get("home")
        if camp or (neighbors and resources.get("wood", 0)):
            home = here
        elif not home and (len(atlas) >= 3 or not location["exits"]):
            # Choose a settlement from places actually visited.
            home = max(atlas, key=lambda s: (
                atlas[s]["camp"], atlas[s]["contacts"], atlas[s]["water"],
                min(atlas[s]["wood"], 3) + min(atlas[s]["food"], 4),
            ))
    if home:
        journal["home"] = home
    if not home:
        return explore(here, atlas, temperament), journal

    if here == home and not camp.get("complete"):
        if goods.get("wood", 0):
            return do("build")
        if resources.get("wood", 0):
            return do("gather", "wood")
        return explore(here, atlas, temperament), journal
    if here == home and not group:
        if tribes_here:
            return do("join_tribe", tribes_here[temperament % len(tribes_here)]["id"])
        # Vary initiative among people discovering a finished camp at once.
        # Each resident may still found a tribe after briefly looking around.
        waiting = dict(journal.get("camp_arrival", {}))
        since = waiting.setdefault(here, turn)
        journal["camp_arrival"] = waiting
        company = sorted([self_id, *neighbors])
        if turn - since < company.index(self_id):
            return None, journal
        return do("found_tribe", text=f'{location["name"]}·{name[:8]}')
    if here != home and not group:
        if goods.get("wood", 0) == 0 and resources.get("wood", 0):
            return do("gather", "wood")
        step = first_step(here, atlas, home)
        if step:
            return do("move", step)

    if not goods.get("basket", 0):
        for material, cost in (("fiber", 2), ("wood", 1)):
            if goods.get(material, 0) < cost and resources.get(material, 0):
                return do("gather", material)
        if goods.get("fiber", 0) >= 2 and goods.get("wood", 0) >= 1:
            return do("craft", "basket")

    if (temperament % 4 != 3 and camp.get("complete") and food > reserve
            and stock.get(carries_food, 0) < reserve):
        return do("deposit", carries_food)
    if here != home and (food > reserve or body["energy"] < 42):
        step = first_step(here, atlas, home)
        if step:
            return do("move", step)
    if body["energy"] < 53 and (camp.get("complete") or survival["clock"]["hour"] >= 19):
        return do("rest")
    if (turn + temperament) % 3 == 0:
        return explore(here, atlas, temperament), journal
    return None, journal

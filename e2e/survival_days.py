"""Run the survival acceptance scenarios on disposable databases. Uses only Python stdlib."""
import json
import os
import secrets
import socket
import subprocess
import sys
import tempfile
import time
from collections import Counter
from contextlib import contextmanager
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]


def api(base, path, *, token=None, method="GET", body=None, expected=200):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    request = Request(base + "/api/" + path, data, headers, method=method)
    try:
        response = urlopen(request, timeout=5)
    except HTTPError as error:
        response = error
    with response:
        result = json.load(response)
        if response.status != expected:
            raise AssertionError(f"{method} {path} {body}: {response.status} {result}")
        return result


@contextmanager
def world(binary, database, day_seconds):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:" + str(sock.getsockname()[1])
    url = "http://" + addr
    env = dict(os.environ, ADDR=addr, DB_PATH=str(database), WORLD_DAY_SECONDS=str(day_seconds))
    with database.with_suffix(".log").open("a+") as log:
        process = subprocess.Popen([str(binary)], env=env, stdout=log, stderr=log)
        try:
            for _ in range(100):
                if process.poll() is not None:
                    log.seek(0)
                    raise RuntimeError(log.read())
                try:
                    api(url, "world")
                    break
                except URLError:
                    time.sleep(0.05)
            else:
                raise TimeoutError("disposable world did not start")
            yield url
        finally:
            process.terminate()
            process.wait(timeout=10)


class Resident:
    def __init__(self, url):
        self.url = url
        self.token = secrets.token_hex(32)
        onboarding = api(url, "onboarding", token=self.token)
        assert onboarding["resident"] is None and onboarding["names"]
        name = onboarding["names"][0]
        birth = api(url, "resident", token=self.token, method="PUT", body={"name": name})
        assert birth["name"] == name
        self.id = birth["id"]
        self.birthplace = birth["location_id"]

    def observe(self):
        return api(self.url, "observe", token=self.token)

    def act(self, kind, *, key=None, expected=200, **fields):
        return api(self.url, "actions", method="POST", token=self.token, expected=expected,
                   body=dict(type=kind, request_id=key or secrets.token_hex(12), **fields))

    def goods(self):
        packs = self.observe()["survival"]["packs"]
        return next((p["goods"] for p in packs if p["resident_id"] == self.id), {})

    def gather_and_build(self):
        self.act("gather", target="wood")
        self.act("build")


def public_events(url):
    events = []
    after = 0
    while True:
        page = api(url, f"events?after={after}")
        events.extend(page["events"])
        if not page["has_more"]:
            return events
        assert page["cursor"] > after
        after = page["cursor"]


def autonomous_days(binary, folder):
    """Real independent controllers choose actions from their own private observations."""
    profiles = ["星禾", "岸青", "岩谷"]
    with world(binary, folder / "autonomous.db", 6) as url:
        running = []
        reported_residents = set()
        try:
            for i, profile in enumerate(profiles):
                cmd = [sys.executable, str(ROOT / "controller/run.py"), "--world", url,
                       "--resident", profile, "--state-dir", str(folder / f"agent-{i}"),
                       "--mode", "strategy", "--rounds", "36", "--interval", "0.55"]
                running.append(subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                                encoding="utf-8"))
            for process in running:
                output, errors = process.communicate(timeout=75)
                if process.returncode:
                    raise RuntimeError("resident controller failed: " + errors[-1000:])
                turns = [json.loads(line) for line in output.splitlines()]
                identities = {(turn["resident_id"], turn["name"]) for turn in turns}
                assert len(identities) == 1, identities
                reported_residents.update(identities)
        finally:
            for process in running:
                if process.poll() is None:
                    process.kill()
                    process.wait()

        events = public_events(url)
        snapshot = api(url, "world")
        assert len(reported_residents) == len(profiles)
        assert reported_residents == {(r["id"], r["name"]) for r in snapshot["residents"]}
        summary = {}
        for r in snapshot["residents"]:
            actions = [e for e in events if e["actor_id"] == r["id"] and e["type"] != "join"]
            days = sorted({e["day"] for e in actions})
            assert len(days) >= 3, (r["name"], days)
            counts = Counter(e["type"] for e in actions)
            assert {"drink", "eat"} <= counts.keys(), (r["name"], counts)
            summary[r["name"]] = {"days": days, "actions": dict(counts)}
        return summary


def resident_rules(binary, folder):
    """Fixed API choices test allowed social alternatives, not generated agent decisions."""
    db = folder / "agreements.db"
    with world(binary, db, 900) as url:
        a, b, c = [Resident(url) for _ in range(3)]
        assert (a.birthplace, b.birthplace, c.birthplace) == ("shoal", "bend", "reeds")
        # A hungry hunter can come back empty even though a local herd exists.
        for _ in range(4):
            meat_before = a.goods().get("meat", 0)
            hunt = a.act("hunt")
            if "空手而归" in hunt["text"]:
                assert a.goods().get("meat", 0) == meat_before
                break
        else:
            raise AssertionError("no empty hunt among the first four attempts")
        a.act("rest")
        c.act("move", target="bend")
        c.act("move", target="shoal")

        # Two residents contribute to one shelter. The second settlement builds independently.
        for actor in (a, c, c, b, b, b):
            actor.gather_and_build()
        a.act("found_tribe", text="浅滩部")
        b.act("found_tribe", text="柳湾部")
        first_rule = "公仓的果子可以先取一份，取用者在营地说一声。"
        other_rule = "柳湾的居民可以自己保管采到的食物。"
        a.act("propose_rule", text=first_rule)
        b.act("propose_rule", text=other_rule)
        public = api(url, "survival")
        tribes = {tribe["name"]: tribe for tribe in public["tribes"]}
        up, down = tribes["浅滩部"], tribes["柳湾部"]
        pact = up["agreements"][0]
        assert pact["author_id"] == a.id and pact["text"] == first_rule
        assert down["agreements"][0]["author_id"] == b.id
        assert down["agreements"][0]["text"] == other_rule
        c.act("join_tribe", target=up["id"])
        seen = next(t for t in c.observe()["survival"]["tribes"] if t["id"] == up["id"])
        assert seen["agreements"][0]["id"] == pact["id"] and c.id in seen["members"]
        c.act("endorse_rule", target=pact["id"])

        def quantity(actor):
            return actor.goods().get("berries", 0)

        def stock():
            camp = next(x for x in api(url, "survival")["camps"] if x["location_id"] == "shoal")
            assert camp["complete"]
            return camp["stock"].get("berries", 0)

        c.act("gather", target="berries")
        before = (quantity(c), quantity(a), stock())
        key = secrets.token_hex(12)
        event = c.act("deposit", target="berries", key=key)
        assert c.act("deposit", target="berries", key=key)["id"] == event["id"]
        assert (quantity(c), quantity(a), stock()) == (before[0]-1, before[1], before[2]+1)
        c.act("withdraw", target="berries", key=key, expected=409)
        # The charter can ask people to speak. The world records a withdrawal even without a speech.
        a.act("withdraw", target="berries")
        assert (quantity(c), quantity(a), stock()) == (before[0]-1, before[1]+1, before[2])
        a.act("give", target=c.id, text="berries")
        assert (quantity(c), quantity(a), stock()) == before
        c.act("give", target=a.id, text="berries")
        def hunter_hunger():
            return a.observe()["survival"]["bodies"][0]["hunger"]
        hunger_before = hunter_hunger()
        a.act("eat", target="berries")
        hunger_after = hunter_hunger()
        assert (quantity(c), quantity(a), stock()) == (before[0]-1, before[1], before[2])
        assert hunger_after < hunger_before
        c.act("leave_tribe")
        before_restart = api(url, "survival")
    with world(binary, db, 900) as url:
        after_restart = api(url, "survival")
        for key in ("tribes", "packs", "camps"):
            assert before_restart[key] == after_restart[key], key
        events = public_events(url)
        assert sum(e["id"] == event["id"] for e in events) == 1
        return {"agreements": [first_rule, other_rule], "camps": len(after_restart["camps"]),
                "empty_hunt_event": hunt["id"], "events": len(events),
                "food_transfer": "deposit → withdraw → give → give → eat",
                "berries": {"gatherer_before_deposit": before[0],
                            "camp_after_deposit": before[2] + 1, "camp_after_withdrawal": before[2],
                            "hunter_ate": 1},
                "hunter_hunger": [hunger_before, hunger_after], "restart": "passed"}


def main():
    with tempfile.TemporaryDirectory(prefix="blue-star-survival-") as tmp:
        folder = Path(tmp)
        binary = folder / "world"
        subprocess.run(["go", "build", "-o", str(binary), "."], cwd=ROOT / "server", check=True)
        controlled = resident_rules(binary, folder)
        independent = autonomous_days(binary, folder)
        print(json.dumps({"scripted_social_fixture": controlled, "autonomous_strategy": independent},
                         indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()

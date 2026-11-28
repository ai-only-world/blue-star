import unittest

from strategy import decide, first_step


RESIDENT = {"name": "江岬", "character": "00000000"}


def senses(*, hunger=10, thirst=10, energy=80, goods=None, neighbors=None, camp=None):
    return {
        "self": {"id": "r-1"},
        "nearby": neighbors or [],
        "heard": [],
        "location": {"id": "bend", "name": "柳湾", "exits": ["reeds", "shoal"]},
        "survival": {
            "clock": {"hour": 7, "day": 1},
            "bodies": [{"resident_id": "r-1", "hunger": hunger, "thirst": thirst, "energy": energy}],
            "packs": [{"resident_id": "r-1", "goods": goods or {}}],
            "sites": [{"location_id": "bend", "water": True,
                       "resources": {"wood": 2, "fiber": 3, "prey": 1, "berries": 3}}],
            "camps": [camp] if camp else [], "tribes": [],
        },
    }


class ResidentStrategyTests(unittest.TestCase):
    def test_needs_drive_recovery_and_rations(self):
        for obs, expected in (
            (senses(thirst=70), {"type": "drink"}),
            (senses(hunger=80, goods={"meat": 1}), {"type": "eat", "target": "meat"}),
            (senses(energy=10), {"type": "rest"}),
            (senses(hunger=55, camp={"location_id":"bend", "complete":True, "stock":{"meat":1}}),
             {"type": "withdraw", "target": "meat"}),
        ):
            with self.subTest(expected=expected):
                self.assertEqual(decide(RESIDENT, obs, {})[0], expected)

    def test_personality_changes_decision_on_identical_perception(self):
        obs = senses()
        gatherer, _ = decide(RESIDENT, obs, {})
        hunter, _ = decide({**RESIDENT, "character": "00000003"}, obs, {})
        self.assertEqual(gatherer, {"type":"gather", "target":"berries"})
        self.assertEqual(hunter, {"type":"hunt"})

    def test_gift_requires_a_present_requester_and_surplus(self):
        recipient = {"id":"r-2", "name":"陆山"}
        obs = senses(goods={"berries":2}, neighbors=[recipient])
        self.assertEqual(decide(RESIDENT, obs, {})[0]["type"], "say")
        obs["heard"] = [{"actor_id": "r-2", "text": "我缺口粮。"}]
        self.assertEqual(decide(RESIDENT, obs, {})[0], {"type": "give", "target": "r-2", "text": "berries"})
        private = {**RESIDENT, "character": "00000003"}
        self.assertNotEqual(decide(private, obs, {})[0]["type"], "give")
        obs["survival"]["bodies"][0]["thirst"] = 70
        action, memory = decide(RESIDENT, obs, {})
        self.assertEqual(action, {"type": "drink"})
        obs["heard"] = []
        obs["survival"]["bodies"][0]["thirst"] = 0
        self.assertEqual(decide(RESIDENT, obs, memory)[0]["type"], "give")
        obs["nearby"] = []
        self.assertNotEqual(decide(RESIDENT, obs, memory)[0]["type"], "give")

    def test_storage_follows_personal_preference_and_preserves_reserve(self):
        obs = senses(goods={"basket":1, "berries":2}, camp={"location_id": "bend", "complete":True, "stock":{}})
        obs["survival"]["tribes"] = [{"id":"t-river", "location_id":"bend", "members":["r-1"]}]
        self.assertEqual(decide(RESIDENT, obs, {})[0], {"type":"deposit", "target":"berries"})
        self.assertNotEqual(decide({**RESIDENT, "character": "00000003"}, obs, {})[0], {"type":"deposit", "target":"berries"})
        obs["survival"]["packs"][0]["goods"]["berries"] = 1
        self.assertNotEqual(decide(RESIDENT, obs, {})[0], {"type":"deposit", "target":"berries"})

    def test_building_and_joining_follow_observed_camp_state(self):
        camp = {"location_id":"bend", "complete":False, "progress":2, "required":3, "stock":{}}
        obs = senses(goods={"berries":2, "wood":1}, camp=camp)
        self.assertEqual(decide(RESIDENT, obs, {})[0], {"type":"build"})
        camp["complete"] = True
        self.assertEqual(decide(RESIDENT, obs, {})[0]["type"], "found_tribe")
        obs["survival"]["tribes"] = [{"id":"t-river", "location_id":"bend", "members":["r-2"]}]
        self.assertEqual(decide(RESIDENT, obs, {})[0], {"type":"join_tribe", "target":"t-river"})

    def test_remembered_route_respects_direction_and_known_exits(self):
        atlas = {"a":{"exits":["b"]}, "b":{"exits":["a", "c"]}}
        self.assertEqual(first_step("a", atlas, "c"), "b")
        self.assertIsNone(first_step("c", atlas, "a"))


if __name__ == "__main__":
    unittest.main()

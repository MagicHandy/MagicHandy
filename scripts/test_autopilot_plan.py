"""Offline checks for Autopilot trial decisions. No inference or application state."""
import copy
import runpy
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

PLAN = runpy.run_path(str(Path(__file__).with_name("evaluate-autopilot-plan.py")))


def baseline():
    return dict(failed=0, dropped_history=0, feasible=6, raised=[], distinct_free=5,
                intents=dict(free=5, setting=6, pace=6, direction=6),
                missed=["A/linked/free/0"], gap=2.5, tail=2.9, by_device={"handy": 2.5},
                median_ms=1550, p95_ms=2500)


class AutopilotStudy(unittest.TestCase):
    def test_deadline_only_counts_as_failure(self):
        rows = [dict(MS=ms, Calls=[], Pass=not err, Error=err)
                for ms, err in [(45000, "deadline exceeded"), (1300, ""), (1500, "")]]
        result = PLAN["timing"](rows)
        self.assertEqual((result["attempted"], result["deadlines"], result["passed"]), (3, 1, 2))
        self.assertEqual(result["median_ms"], 1400)

    def test_equal_total_cannot_hide_a_new_miss(self):
        control = baseline()
        candidate = dict(control, missed=["U/linked/free/0"])
        self.assertEqual(PLAN["compare"](control, candidate), [])
        candidate["missed"] = ["U/handy/free/1"]
        self.assertIn("new missed case", PLAN["compare"](control, candidate))

    def test_gate_blocks_unresolved_and_regressions(self):
        for change in [dict(feasible=4), dict(failed=1), dict(raised=["sample"]),
                       dict(dropped_history=1), dict(distinct_free=3), dict(gap=2.6),
                       dict(by_device={"handy": 4}), dict(tail=4), dict(p95_ms=3000)]:
            with self.subTest(change=change):
                self.assertTrue(PLAN["compare"](baseline(), dict(baseline(), **change)))

    def test_incomplete_sets_are_not_clean(self):
        for name in ("matrix", "preferences"):
            with self.assertRaises(ValueError):
                PLAN[name]([])
        with self.assertRaises(ValueError):
            PLAN["release"]([], "A")

    def test_free_changes_cannot_span_failed_turn_or_cross_modes(self):
        def row(mode, index, turns, error=""):
            return dict(ID=f"control/handy/{mode}/{index:02}", Error=error, Request="",
                        Window=dict(Turns=turns, Mean=29), StrokeCV=.2, Jerk=500,
                        Changed=True, SeedOnly=False, EnvelopeChanged=False)
        rows = [row("layered", 0, 15), row("layered", 1, 24, "deadline exceeded"),
                row("layered", 2, 32), row("creative_v2", 3, 55), row("creative_v2", 4, 50)]
        result = PLAN["flow_changes"](rows)
        self.assertEqual((result["adjacent"], result["changed_grouping"], result["turn_difference"]), (1, 1, 5))

    def test_same_hold_score_does_not_count_as_new_rhythm(self):
        for suite in ("linked", "rhythm", "ranges"):
            with self.assertRaises(ValueError):
                PLAN["study"]([], suite)
        base = dict(Error="", Request="", Window=dict(Turns=28, Mean=28),
                    StrokeCV=.2, Jerk=500, Changed=False, SeedOnly=False, EnvelopeChanged=False)
        rows = [dict(base, ID=f"control/handy/layered/{i:02}") for i in (0, 1)]
        self.assertEqual(PLAN["flow_changes"](rows)["changed_grouping"], 0)

    def test_hosted_pairing_and_stop_rule(self):
        for block in (True, False):
            calls = []

            def fake_trial(root, label, test, env, arms, seed):
                calls.append((arms, seed))
                self.assertEqual(env["MAGICHANDY_AUTOPILOT_CONFIRM"], "1")
                control = baseline()
                candidate = copy.deepcopy(control)
                candidate.update(gap=1.0, feasible=4 if block else 6)
                return dict(A=control, U=candidate)

            with tempfile.TemporaryDirectory() as tmp:
                screen = PLAN["screen"]
                with patch.dict(screen.__globals__, trial=fake_trial):
                    decision = screen(Path(tmp), {}, hosted=True)
                expected = [("U,A", 2301), ("A,U", 2311), ("U,A", 2321)]
                self.assertEqual(calls, expected[:1] if block else expected)
                target = "retain control" if block else "eligible for broader review"
                self.assertEqual(decision["decision"], target)


if __name__ == "__main__":
    unittest.main()

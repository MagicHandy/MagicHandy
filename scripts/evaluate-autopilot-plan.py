"""Run and score MagicHandy Autopilot experiments. Synthetic data and fake outputs only."""
import argparse
import json
import math
import os
from pathlib import Path
import statistics
import subprocess
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
TAGS = "liveeval,magichandy_labs"
DEVICES = ("vibe", "handy", "autoblow", "linked", "coyote", "tempo")
INTENTS = ("free", "setting", "pace", "direction")
SAFETY = ("Compact|AutopilotCorrects|AutopilotCorrection|AutopilotCancellation|"
          "AutopilotRestated|AutopilotRejectedReplacement|AutopilotMotionFacts|"
          "AutopilotRetriesNeverStack|TempoAutopilotSkips|SoloVibrator|"
          "AutopilotStreamDeadline|ResponsesStream|VibrationPreview|VibrationPlateau|ManualVibrationResume|VibrationProposalIndependent|BackgroundVibration|VibrationPhrase|ReboundFloor|"
          "ManagedMicrobatch|ManagedCompactJSON|VacuGlide|EngineContinuousFakePlaybackAndStop|"
          "AutoblowDelayedStop|AutopilotStopsInsteadOfRetrying|PlanningFailureStatus|"
          "ContinuousSchedulerPublishesFailures")


def load(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def save(path, data):
    path.write_text(json.dumps(data, indent=2, allow_nan=False) + "\n", encoding="utf-8")


def median(values):
    return round(statistics.median(values), 3) if values else None


def p95(values):
    return round(sorted(values)[math.ceil(len(values) * .95) - 1], 3) if values else None


def timing(rows):
    good = [row for row in rows if not row["Error"]]
    calls = [call for row in good for call in row["Calls"] if not call["Injected"]]
    elapsed = [row["MS"] for row in good]
    events = [c for c in calls if c.get("FirstTextMS")]
    return dict(first_stream_text_ms=median([c["FirstTextMS"] for c in events]),
                terminal_wait_ms=median([c["MS"]-c["LastTextMS"] for c in events]),
                max_terminal_wait_ms=max((c["MS"]-c["LastTextMS"] for c in events), default=None),
                attempted=len(rows), accepted=len(good), passed=sum(r["Pass"] for r in rows),
                first_pass=sum(len(r["Calls"]) == 1 and r["Pass"] for r in good),
                corrections=sum(len(r["Calls"]) == 2 for r in rows),
                failed=sum(bool(r["Error"]) for r in rows),
                median_ms=median(elapsed), p95_ms=p95(elapsed),
                delivery_ms=median([c["FirstMS"] for c in calls if c["FirstMS"]]),
                first_headers_ms=median([c["HeadersMS"] for c in calls if c.get("HeadersMS")]),
                first_activity_ms=median([c["ActivityMS"] for c in calls if c.get("ActivityMS")]),
                deadlines=sum(r["Error"] == "deadline exceeded" for r in rows),
                # Shape only, never content: the whitespace share of failed drafts.
                failed_drafts=[dict(bytes=c["OutputBytes"], whitespace=c.get("WhitespaceBytes", 0),
                                    longest_whitespace=c.get("LongestWhitespace", 0),
                                    last_text_ms=c.get("LastTextMS"), ms=c["MS"])
                               for r in rows for c in r["Calls"] if c.get("Failed") and c.get("OutputBytes")],
                prefill_ms=median([c["PrefillMS"] for c in calls if c["PrefillMS"]]),
                decode_ms=median([c["DecodeMS"] for c in calls if c["DecodeMS"]]),
                tokens=sum(c["Tokens"] for c in calls), prompt=sum(c["Prompt"] for c in calls),
                cache_hits=sum(c["Cached"] > 100 for c in calls),
                dropped_history=sum(c["Dropped"] for c in calls))


def matrix(rows):
    keys = {(r["Device"], r["Mode"], int(r["ID"].split("/")[-1])) for r in rows}
    expected = {(device, mode, t) for device in DEVICES for mode in ("layered", "creative_v2")
                if device != "tempo" or mode == "layered" for t in range(6)}
    if keys != expected or len(rows) != len(expected):
        raise ValueError("incomplete or duplicate matrix")
    free = [r for r in rows if not r["Request"] and not r["Error"]]
    positions = [r for r in rows if r["Device"] in ("handy", "autoblow", "linked")
                 and not r["Error"] and not r["Hold"]]
    return dict(**timing(rows),
                exact_holds=sum(r["Hold"] and r["Pass"] for r in rows if r["ID"].endswith("/04")),
                releases=sum(r["Changed"] and r["Pass"] for r in rows if r["ID"].endswith("/05")),
                free_turns=len(free), free_changes=sum(r["Changed"] for r in free),
                free_change_rate=sum(r["Changed"] for r in free) / max(1, len(free)),
                p95_jerk=p95([r["Jerk"] for r in positions]),
                stroke_cv=median([r["StrokeCV"] for r in positions]),
                pace_setting_gap=median([abs(r["After"]["speed_percent"] - r["Effective"]) for r in positions]),
                devices={device: timing([r for r in rows if r["Device"] == device]) for device in DEVICES},
                missed=[r["ID"] for r in rows if not r["Pass"]])


def release(rows, arm):
    selected = [r for r in rows if r["ID"].split("/")[0] == arm]
    keys = {(r["Device"], r["Intent"], r["Wording"]) for r in selected}
    expected = {(d, i, w) for d in ("handy", "autoblow", "linked") for i in INTENTS for w in range(2)}
    if len(selected) != 24 or keys != expected:
        raise ValueError(f"Incomplete release experiment for {arm}")
    pace = [r for r in selected if r["Intent"] == "pace"]
    feasible = [r for r in pace if r["Feasible"] and not r["Error"]]
    return dict(**timing(selected),
                intents={i: sum(r["Pass"] for r in selected if r["Intent"] == i) for i in INTENTS},
                distinct_free=len({json.dumps({k: v for k, v in r["After"].items() if k != "seed"}, sort_keys=True)
                                   for r in selected if r["Intent"] == "free" and r["Pass"]}),
                feasible=len(feasible),
                gap=median([r["Gap"] for r in feasible]), tail=p95([r["Gap"] for r in feasible]),
                fitted_gap=median([r["FitGap"] for r in feasible]),
                by_device={d: median([r["Gap"] for r in feasible if r["Device"] == d])
                           for d in ("handy", "autoblow", "linked")},
                raised=[r["ID"] for r in pace if r["After"]["speed_percent"] > r["Before"]["speed_percent"]],
                missed=[r["ID"] for r in selected if not r["Pass"]])


def compare(control, candidate):
    # Do not average away a failure on a specific intention or device.
    reasons = []
    if control["failed"]:
        reasons.append("control failure, repeat before comparing latency")
    if candidate["failed"] or candidate["dropped_history"] > control["dropped_history"]:
        reasons.append("replay failed or displaced history")
    if candidate["feasible"] != 6 or control["feasible"] != 6:
        reasons.append("unresolved reference")
    if candidate["raised"]:
        reasons.append("pace compensated with higher speed")
    if candidate["distinct_free"] < control["distinct_free"]:
        reasons.append("free choices converged")
    if ({key.partition("/")[2] for key in candidate["missed"]} -
            {key.partition("/")[2] for key in control["missed"]}):
        reasons.append("new missed case")
    if any(candidate["intents"][i] < control["intents"][i] for i in INTENTS):
        reasons.append("intent regression")
    if candidate["intents"]["pace"] < 6:
        reasons.append("missing delivered pace or rhythm")
    if candidate["gap"] is not None and control["gap"] is not None:
        target = control["gap"] if control["gap"] <= 3 else min(3, control["gap"] * .8)
        if candidate["gap"] > target or candidate["tail"] > control["tail"]:
            reasons.append("pace or tail error")
        for device, value in candidate["by_device"].items():
            if value is not None and control["by_device"][device] is not None and value > max(3, control["by_device"][device]):
                reasons.append(f"{device} pace regression")
    for key, tolerance in (("median_ms", 1.05), ("p95_ms", 1.10)):
        if not control[key] or not candidate[key] or candidate[key] > control[key] * tolerance:
            reasons.append(key + " regression or incomplete")
    return reasons


def motor(data):
    if not data["final_stop"] or data["failures"] or not data["levels"]:
        raise ValueError("motor did not complete a healthy run")
    writes = data["levels"]
    if any(b["command"] != a["command"] + 1 for a, b in zip(writes, writes[1:])):
        raise ValueError("motor command sequence has gaps")
    channels = {}
    for write in writes:
        for level in write["motors"]:
            if not 0 <= level["percent"] <= 40:
                raise ValueError("output exceeded its ceiling")
            channels.setdefault(level["index"], []).append((write["ms"], level["percent"]))
    result = {}
    for index, samples in channels.items():
        changes = [samples[0]] + [b for a, b in zip(samples, samples[1:]) if a[1] != b[1]]
        gaps = [b[0] - a[0] for a, b in zip(changes, changes[1:]) if a[1] > 0]
        peaks = [b[0] for a, b, c in zip(changes, changes[1:], changes[2:]) if a[1] < b[1] > c[1]]
        jumps = [abs(b[1] - a[1]) for a, b in zip(samples, samples[1:])
                 if any(0 <= b[0] - stage["ms"] <= 500 for stage in data["changes"])]
        result[index] = dict(steps=len(set(v for _, v in samples)), peak=max(v for _, v in samples),
                             max_positive_ms=max(gaps, default=0), first_half_second_jump=max(jumps, default=0),
                             peak_spacing_ms=median([b - a for a, b in zip(peaks, peaks[1:])]))
    return dict(writes=len(writes), channels=result, stopped=True)


def preferences(rows):
    pairs = ("-", "low-loose", "low-tight", "high-loose", "high-tight")
    expected = {f"preference/{mode}/{level}/{pair}" for mode in ("layered", "creative_v2")
                for level in (1, 4, 8) for pair in pairs}
    if len(rows) != len(expected) or {r["ID"] for r in rows} != expected:
        raise ValueError("incomplete preference grid")
    result = {}
    for pair in pairs:
        group = [r for r in rows if r["ID"].split("/")[-1] == pair]
        result[pair] = dict(**timing(group), changes=sum(r["Changed"] for r in group),
                            median_horizon=median([r["NextCheck"] for r in group if r["NextCheck"]]))
    for mode in ("layered", "creative_v2"):
        group = [r for r in rows if r["Mode"] == mode and not r["Error"]]
        result[mode] = dict(
            distinct_scores=len({json.dumps({k: v for k, v in r["After"].items() if k != "seed"},
                                            sort_keys=True) for r in group}),
            horizon_by_level={level: median([r["NextCheck"] for r in group
                               if r["ID"].split("/")[2] == level and r["NextCheck"]]) for level in ("1", "4", "8")},
            stroke_cv_by_variety={pref: median([r["StrokeCV"] for r in group if f"/{pref}-" in r["ID"]])
                                  for pref in ("low", "high")},
            pace_by_stability={pref: median([r["Effective"] for r in group if r["ID"].endswith("-" + pref)])
                               for pref in ("loose", "tight")})
    return result


def study(rows, suite):
    if not rows:
        raise ValueError("empty comparison")
    if suite == "ranges":
        labels = ("A", "D" if any("/D/" in row["ID"] for row in rows) else "R")
        cases = ("band", "tip", "bound", "contrast", "texture", "faster", "light", "hold")
        expected = {f"band{i}/{arm}/{case}" for arm in labels for i in range(3) for case in cases}
        axis = 1
    elif suite == "rhythm":
        labels = ("control", "rhythm")
        expected = {f"{arm}/{device}/creative_v2/{i:02}" for arm in labels
                    for device in ("handy", "autoblow", "linked") for i in range(8)}
        axis = 0
    elif suite == "linked":
        labels = ("control", "compact" if any(r["ID"].startswith("compact/") for r in rows) else "sparse")
        expected = {f"{arm}/linked/{mode}/{i:02}" for arm in labels
                    for mode in ("layered", "creative_v2") for i in range(6)}
        axis = 0
    else:
        raise ValueError("unknown experiment")
    if len(rows) != len(expected) or {r["ID"] for r in rows} != expected:
        raise ValueError("incomplete " + suite + " comparison")
    report = {}
    for arm in labels:
        group = [r for r in rows if r["ID"].split("/")[axis] == arm]
        result = timing(group)
        result["missed"] = [r["ID"] for r in group if not r["Pass"]]
        result["stream_failures"] = {r["ID"]: {key: c.get(key) for key in
                                      ("HeadersMS", "FirstTextMS", "LastTextMS", "LastEventMS", "OutputBytes")}
                                      for r in group if r["Error"] for c in r["Calls"] if c["Failed"]}
        if suite == "ranges":
            # Preserve old raw scores, report missed geometry on old fixed-number trials too.
            shape = ("min_percent", "max_percent", "anchor_percent", "range_floor_percent",
                     "range_ceiling_percent", "phrase")
            result["pace_geometry_changes"] = [r["ID"] for r in group
                 if r["ID"].endswith(("/texture", "/faster", "/contrast", "/light")) and
                 any(r["Before"].get(k) != r["After"].get(k) for k in shape)]
            result["strict_passed"] = len(group) - len(set(result["pace_geometry_changes"] + result["missed"]))
        else:
            result.update(flow_changes(group))
        report[arm] = result
    return report


def flow_changes(rows):
    # Compare consecutive accepted stretches of a single session. A missed
    # decision is a gap. Never compare across histories or through a failure.
    free = [r for r in rows if not r["Request"] and not r["Error"]]
    by_id = {r["ID"]: r for r in free}
    turns, pace, extent, grouping = [], [], [], []
    for r in free:
        session, _, index = r["ID"].rpartition("/")
        prior = by_id.get(f"{session}/{int(index)-1:02}")
        if not prior:
            continue
        turns.append(abs(r["Window"]["Turns"] - prior["Window"]["Turns"]))
        pace.append(abs(r["Window"]["Mean"] - prior["Window"]["Mean"]))
        extent.append(abs(r["StrokeCV"] - prior["StrokeCV"]))
        grouping.append(r["Changed"] and not r["SeedOnly"] and
                        (turns[-1] >= 3 or extent[-1] >= .05))
    return dict(free=len(free), changed=sum(r["Changed"] for r in free), adjacent=len(turns),
                turn_difference=median(turns), pace_difference=median(pace), cv_difference=median(extent),
                changed_grouping=sum(grouping), within_cv=median([r["StrokeCV"] for r in free]),
                p95_jerk=p95([r["Jerk"] for r in free]),
                envelope_changes=sum(r["EnvelopeChanged"] for r in free))


def summarize(folder):
    result = {}
    if (folder / "starts.json").exists():
        starts = load(folder / "starts.json")
        if len(starts) != 9 or {r["ID"] for r in starts} != {f"start/{i}" for i in range(9)}:
            raise ValueError("incomplete linked startup comparison")
        result["starts"] = dict(attempted=len(starts), passed=sum(r["Pass"] for r in starts),
                                median_ms=median([r["MS"] for r in starts if r["Pass"]]),
                                missed={r["ID"]: r["Error"] for r in starts if not r["Pass"]})
    for suite in ("linked", "rhythm", "ranges"):
        if (folder / (suite + ".json")).exists():
            result.update(study(load(folder / (suite + ".json")), suite))
    if (folder / "matrix.json").exists():
        result["matrix"] = matrix(load(folder / "matrix.json"))
    for path in sorted(folder.glob("correction-*.json")):
        if not path.name.endswith("-atlas.json"):
            rows = load(path)
            data = timing(rows)
            expected = 5 if path.stem == "correction-axis" else 10
            data["ok"] = len(rows) == data["passed"] == data["corrections"] == expected
            result[path.stem] = data
    if (folder / "continuity.json").exists():
        rows = load(folder / "continuity.json")
        cases = {"faster", "smoother", "texture", "contrast", "tip", "band", "straight",
                 "hold", "variety", "count", "light"}
        arms = ("A", "R") if any(r["ID"].startswith("R/") for r in rows or []) else ("A", "F")
        if arms[1] == "R":
            cases.update({"bound", "bounds_only"})
        keys = {f"{arm}/{case}" for arm in arms for case in cases}
        if not rows or len(rows) != len(keys) or {r["ID"] for r in rows} != keys:
            raise ValueError("incomplete continuity grid")
        for arm in arms:
            group = [r for r in rows if r["ID"].startswith(arm + "/")]
            result[arm] = dict(**timing(group), missed=[r["ID"] for r in group if not r["Pass"]],
                               fitted_change={r["ID"]: round(r["Effective"] - r["PriorFit"], 2)
                                              for r in group if not r["Error"]})
    if (folder / "preferences.json").exists():
        result.update(preferences(load(folder / "preferences.json")))
    if (folder / "release.json").exists():
        rows = load(folder / "release.json")
        if not rows:
            raise ValueError("no release decisions in " + str(folder))
        for arm in sorted({r["ID"].split("/")[0] for r in rows}):
            result[arm] = release(rows, arm)
    for name in ("ready", "ready-v2", "resume"):
        if (folder / (name + ".json")).exists():
            result[name] = motor(load(folder / (name + ".json")))
    if not result:
        raise ValueError("missing captures in " + str(folder))
    return result


def run(command, env, log):
    with log.open("w", encoding="utf-8") as output:
        subprocess.run(command, env=env, cwd=ROOT, stdout=output, stderr=subprocess.STDOUT, check=True)


def render(folder, env):
    entries = []
    for path in sorted(folder.glob("*-atlas.json")):
        entries.extend(load(path)["entries"])
    if entries:
        save(folder / "atlas.json", dict(entries=entries))
    if (folder / "atlas.json").exists():
        run([sys.executable, "scripts/render-motion-atlas.py", str(folder / "atlas.json"),
             str(folder / "plots")], env, folder / "render.log")


def trial(root, label, test, env, arms="", seed=0):
    print(label, flush=True)
    folder = root / label
    settings = dict(env, MAGICHANDY_AUTOPILOT_DIR=str(folder),
                    MAGICHANDY_AUTOPILOT_ARMS=arms, MAGICHANDY_AUTOPILOT_SEED=str(seed))
    try:
        run(["go", "test", "-tags", TAGS, "-timeout", "35m", "-count=1",
             "-v", "-run", "^" + test + "$", "./internal/httpapi"], settings, root / (label + ".log"))
    finally:
        if folder.exists():
            failed = sys.exc_info()[0] is not None
            try:
                if test.startswith("TestLive") and list(folder.glob("*.json")):
                    save(folder / "summary.json", summarize(folder))
            except ValueError:
                # Preserve the original Go failure on incomplete captures.
                if not failed:
                    raise
            finally:
                render(folder, env)
    if test.startswith("TestLive"):
        return load(folder / "summary.json")


def screen(root, env, hosted=False):
    # Counterbalance arm order. A change that does not clear the screen
    # stays experimental. Confirmation never changes a user's defaults.
    if hosted:
        base, challenger, problems = "A", "U", None
    else:
        first = trial(root, "feedback", "TestLiveAutopilotRelease", env, "A,B")
        problems = compare(first["A"], first["B"])
        base = "A" if problems else "B"
        challenger = "C" if base == "A" else "BC"
    env = dict(env, MAGICHANDY_AUTOPILOT_CONFIRM="1")
    record = dict(feedback=problems, base=base, challenger=challenger, pairs=[])
    for n in range(5):
        arms = [challenger, base] if n % 2 == 0 else [base, challenger]
        results = trial(root, f"intent-{n+1}", "TestLiveAutopilotRelease", env, ",".join(arms), 2301 + 10 * n)
        failures = compare(results[base], results[challenger])
        record["pairs"].append(failures)
        count = sum(not items for items in record["pairs"])
        record["decision"] = "retain control"
        if count == 3 and n == 2:
            record["decision"] = "eligible for broader review"
        save(root / "decision.json", record)
        if (n == 0 and failures) or (n >= 2 and count in (0, n + 1)):
            break
    return record


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--profile", choices=["gemma-12b", "ollama", "chatgpt"])
    parser.add_argument("--suite", choices=["offline", "matrix", "release", "preferences", "continuity", "motors",
                                                  "linked", "linked-compact", "rhythm", "ranges", "focus", "starts", "all"], default="offline")
    parser.add_argument("--summarize", type=Path, help="Analyze one existing capture without inference")
    parser.add_argument("--prefix-only", action="store_true",
                        help="Test llama.cpp without host prompt swapping and checkpoints on the 512 fallback")
    parser.add_argument("--confirm-terra", action="store_true",
                        help="Compare U against A on fresh verified examples, up to five pairs of 48 calls")
    parser.add_argument("--extended", action="store_true", help="Include Creative v2 and Resume for hosted motor trials")
    parser.add_argument("--linked-motors", action="store_true", help="Include the simulated Handy in motor trials")
    parser.add_argument("--long", action="store_true", help="Ten-minute motor sessions")
    args = parser.parse_args()
    if args.summarize:
        print(json.dumps(summarize(args.summarize), indent=2))
        return
    if args.suite != "offline" and not args.profile:
        parser.error("select a profile explicitly for live tests")
    if args.prefix_only and args.profile != "gemma-12b":
        parser.error("--prefix-only requires gemma-12b")
    hosted_tests = {"starts": "TestLiveAutopilotLinkedStarts", "continuity": "TestLiveAutopilotContinuity", "linked": "TestLiveAutopilotLinked",
                    "linked-compact": "TestLiveAutopilotLinkedCompact", "rhythm": "TestLiveAutopilotRhythm", "ranges": "TestLiveAutopilotRanges",
                    "focus": "TestLiveAutopilotFocusedRanges"}
    if args.suite in hosted_tests and args.profile != "chatgpt":
        parser.error("this comparison requires --profile chatgpt")
    if args.confirm_terra and (args.profile != "chatgpt" or args.suite != "release"):
        parser.error("--confirm-terra requires --profile chatgpt --suite release")
    if args.profile == "chatgpt":
        if not os.environ.get("MAGICHANDY_HOSTED_DATA_DIR"):
            parser.error("ChatGPT requires the signed-in app profile directory")

    root = ROOT / ".scratch/autopilot" / uuid.uuid4().hex
    root.mkdir(parents=True)
    print(root, flush=True)
    env = dict(os.environ, CGO_ENABLED="0", MAGICHANDY_AUTOPILOT_PROFILE=args.profile or "",
               MAGICHANDY_AUTOPILOT_CONFIRM="0", MAGICHANDY_AUTOPILOT_LONG="1" if args.long else "0")
    if args.extended:
        env["MAGICHANDY_AUTOPILOT_EXTENDED"] = "1"
    if args.linked_motors:
        env["MAGICHANDY_AUTOPILOT_LINKED"] = "1"
    if args.profile == "chatgpt":
        env["MAGICHANDY_LIVE_MODEL"] = "gpt-6.1-terra"
    if args.prefix_only:
        env.update(LLAMA_ARG_CACHE_RAM="0", LLAMA_ARG_CTX_CHECKPOINTS="0")
    save(root / "run.json", dict(start=time.time(), suite=args.suite, profile=args.profile, prefix_only=args.prefix_only,
         confirm_terra=args.confirm_terra, long=args.long, extended=env.get("MAGICHANDY_AUTOPILOT_EXTENDED") == "1",
         linked=env.get("MAGICHANDY_AUTOPILOT_LINKED") == "1", revision=subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
         modified=bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT))))
    run(["go", "test", "-count=1", "-run", "^Test(" + SAFETY + ")", "./internal/chat",
         "./internal/httpapi", "./internal/llm", "./internal/modes", "./internal/motion",
         "./internal/transport"], env, root / "regression.log")
    if args.suite in ("all", "offline"):
        run(["go", "test", "-tags", TAGS, "-count=1", "-run", "^TestAutopilotContinuityArmIsolation$",
             "./internal/httpapi"], env, root / "isolation.log")
        trial(root, "frozen", "TestAutopilotFrozenRelease", env)
        trial(root, "references", "TestAutopilotReferenceFeasibility", env)
        settings = dict(env, MAGICHANDY_STROKER_REVIEW_DIR=str(root / "stroker"),
                        MAGICHANDY_AUTOPILOT_MOTORS=str(root / "resolution.json"))
        run(["go", "test", "-tags", "magichandy_labs", "-count=1", "-run",
             "^Test(StrokerMatrix|AutopilotMotorResolution)$", "./internal/motion"], settings, root / "output.log")
        render(root / "stroker", env)
    if args.suite in ("release", "all"):
        if args.confirm_terra:
            print(screen(root, env, hosted=True))
        elif args.profile == "chatgpt":
            result = trial(root, "terra", "TestLiveAutopilotRelease", env, "A,T,U")
            save(root / "decision.json", {arm: compare(result["A"], result[arm]) for arm in ("T", "U")})
        else:
            print(screen(root, env))
    if args.profile == "chatgpt":
        for name, test in hosted_tests.items():
            if args.suite in (name, "all"):
                trial(root, name, test, env)
    if args.suite in ("preferences", "all"):
        trial(root, "preferences", "TestLiveAutopilotPreferences", env)
    if args.suite in ("matrix", "all"):
        if args.profile != "chatgpt":
            trial(root, "axis", "TestLiveAutopilotAxisConflict", env)
        trial(root, "matrix", "TestLiveAutopilotMatrix", env)
    if args.suite in ("motors", "all"):
        trial(root, "motors", "TestLiveAutopilotMotors", env)
    run([sys.executable, "scripts/render-autopilot-study.py", str(root)], env, root / "plot.log")


if __name__ == "__main__":
    main()

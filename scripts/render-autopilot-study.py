"""Render synthetic Autopilot output comparisons from the opt-in Go captures."""
import argparse
import json
import random
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
import numpy as np


def load(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def grid(path, series, cols=5, title="Commanded estimates"):
    if not series:
        return
    rows = (len(series) + cols - 1) // cols
    fig, axes = plt.subplots(rows, cols, squeeze=False, figsize=(max(9, cols*2.7), rows*1.18+.6))
    fig.subplots_adjust(left=.025, right=.98, top=1-.49/(rows*1.18+.6), bottom=.04, wspace=.18, hspace=.55)
    fig.suptitle(title, x=.025, ha="left", color="#203850", fontsize=11, fontweight="bold")
    for ax in axes.flat:
        ax.set_axis_off()
    for ax, (name, tracks) in zip(axes.flat, series):
        ax.set_title(name, loc="left", fontsize=7, pad=0)
        for (x, y, step), color in zip(tracks, ("#246698", "#be5a24", "#526174")):
            ax.plot(x, y, color=color, linewidth=.9, drawstyle="steps-post" if step else "default")
        ax.margins(x=0, y=.08)
    fig.savefig(path, dpi=115)
    plt.close(fig)


def plot_motors(folder):
    series = []
    for name in ("ready", "ready-v2", "resume"):
        path = folder / (name + ".json")
        if not path.exists():
            continue
        data = load(path)
        if not data.get("levels"):
            series.append((f"{name}     no scalar writes recorded", []))
            continue
        times = [v["ms"]/1000 for v in data["levels"]]
        tracks = []
        for channel in range(len(data["levels"][0]["motors"])):
            values = [v["motors"][channel]["percent"] for v in data["levels"]]
            tracks.append((times, values, True))
        series.append((f"{name}     {len(times)} writes    peak {data['peak_command_percent']:.1f}%", tracks))
    grid(folder / "motors.png", series, 1,
         "Motor output over time")
    matrix = folder / "matrix.json"
    if matrix.exists():
        curves = [(row["ID"], [(np.arange(len(row["Samples"])), row["Samples"], False)])
                  for row in load(matrix) if row["Samples"]]
        grid(folder / "tempo.png", curves, 3, "Native tempo, 30 second previews")


def resolution(folder):
    path = folder / "resolution.json"
    if not path.exists():
        return
    rows = load(path)
    settled_waves(folder, rows)
    results = []
    for row in rows:
        v = row["Vibration"]
        s = v["spec"]
        steps = np.array(v["motor_steps"])
        n = int(s["period_seconds"] * 10)
        size = min(len(steps), 3*n)
        name = f"{s['mode']} {s.get('accent','')} {s.get('beats',1)}  {row['Resolution']} steps  max {v['ceiling_percent']}  +{v['tick_offset_ms']} ms"
        if s["max_percent"] == 50:
            name = (f"{s['period_seconds']}s  {s['min_percent']}–50%   {row['Resolution']} steps "
                    f"max {v['ceiling_percent']}  +{v['tick_offset_ms']} ms")
        if not row["AccentSurvived"] or row["PlateauMS"] > 2000:
            name += "  *"
        scale = 10000 / (row["Resolution"] * v["ceiling_percent"])
        results.append((name, [(np.arange(size), v["drive_percent_of_max"][:size], False),
                               (np.arange(size), steps[:size]*scale, True)]))
    for i in range(0, len(rows), 50):
        grid(folder / f"motor-steps-{i//50:02}.png", results[i:i+50], 5,
             "Requested drive and quantized motor steps, first three periods    * review accent or plateau")


def settled_waves(folder, rows):
    """Compare only the tested wave fixtures on one coarse motor."""
    studies = {}
    for row in rows:
        v, spec = row["Vibration"], row["Vibration"]["spec"]
        if (row["Resolution"] == 20 and v["ceiling_percent"] == 20 and v["tick_offset_ms"] == 0
                and spec["mode"] == "wave" and spec["max_percent"] == 50):
            studies[spec["min_percent"], spec["period_seconds"]] = v
    if not all((floor, period) in studies for floor in (35, 25) for period in (2, 8)):
        return
    fig, axes = plt.subplots(2, 2, figsize=(11, 5.7))
    fig.subplots_adjust(left=.07, right=.97, top=.78, bottom=.16, hspace=.65, wspace=.15)
    fig.suptitle("Why a repeating wave can feel steady", x=.07, ha="left", y=.967,
                 weight="bold", fontsize=17, color="#203850")
    fig.text(.07, .878, "Simulated 20-step motor at 20% Max     •     Drive in blue, commanded motor level in orange",
             fontsize=10, color="#526174")
    for i, floor in enumerate((35, 25)):
        for j, period in enumerate((2, 8)):
            v = studies[floor, period]
            ax = axes[i, j]
            x = np.arange(241)/10
            ax.set(xlim=(0, 24), ylim=(-.6, 11), yticks=[0, 5, 10], xticks=[0, 4, 8, 12, 16, 20, 24])
            ax.spines[:].set_visible(False)
            ax.tick_params(length=0, colors="#53687a", labelsize=9)
            ax.grid(axis="y", color="#dce4ea", linewidth=.7)
            ax.plot(x, np.array(v["drive_percent_of_max"][:241])*.2, lw=1.55, color="#246698")
            ax.step(x, np.array(v["motor_steps"][:241])*5, where="post", lw=2, color="#be5a24")
            ax.set_title(f"{period} s wave   /   {floor}–50% of Max", loc="left", fontsize=11, color="#203850")
    fig.text(.07, .04, "Seconds across the bottom. Motor level is a percentage of device capacity. Both rows use the same peak.",
             color="#415873", fontsize=10)
    fig.savefig(folder / "settled-waves.png", dpi=140)
    plt.close(fig)


def joins(folder):
    path = folder / "stroker" / "joins.json"
    if not path.exists():
        return
    rows = load(path)
    # Use the production sampler's analytic edit trace and wire points.
    # Each wire trace has its own append boundary. Keep time relative to it.
    for key in ("PeakJ", "Delay", "Ratio"):
        out = []
        for row in sorted(rows, key=lambda r: r[key], reverse=True)[:5]:
            x, y, velocity = np.asarray(row["Samples"]).T
            out.append((row["ID"], [(x, y, False)]))
            for wire in row["Wire"]:
                if wire["Path"] and wire["Points"]:
                    a, b = np.asarray(wire["Path"]).T
                    c, e = np.asarray(wire["Points"]).T
                    out.append((wire["Name"], [(a, b, False), (c, e, False)]))
                else:
                    out.append(("Failed path", []))
        grid(folder / f"join-{key}.png", out, 5, f"Five highest {key} edits and their four transport mappings")


def plot_continuity(folder):
    path = folder / "continuity.json"
    if not path.exists():
        return
    records = {r["ID"]: r for r in load(path)}
    if "R/band" not in records:
        return
    atlas = load(folder / "continuity-atlas.json")
    curves = {r["id"]: r for r in atlas["entries"]}
    comparisons = [
        ("before/faster", "R/faster", "More travel per second at the 55% ceiling", "Starting pattern", "Trial prompt"),
        ("A/texture", "R/texture", "Higher mean at a fixed 48% setting", "Current prompt", "Trial prompt"),
        ("A/band", "R/band", "Every return to the top of the 5–95% band", "Current prompt", "Trial prompt"),
        ("R/band", "R/tip", "Two different requests at 44%", "Top of the band", "Device tip"),
    ]
    fig, axes = plt.subplots(len(comparisons), 2, figsize=(12, 10))
    fig.subplots_adjust(left=.07, right=.97, top=.84, bottom=.08, hspace=.96, wspace=.16)
    fig.suptitle("How timing and reach affect motion at the same speed setting", x=.07, y=.978,
                 ha="left", color="#203850", fontsize=17, fontweight="bold")
    fig.text(.07, .934, "Synthetic Layered trials with ChatGPT / Terra     •     Commanded position over the first six seconds",
             color="#415873", fontsize=11)
    for i, (left, right, title, name1, name2) in enumerate(comparisons):
        fig.text(.07, axes[i, 0].get_position().y1 + .046, title, weight="bold", color="#203850", fontsize=13)
        for j, (key, label) in enumerate(((left, name1), (right, name2))):
            ax = axes[i, j]
            ax.set(xlim=(0, 6), ylim=(-4, 104), yticks=[0, 50, 100])
            ax.spines[:].set_visible(False)
            ax.tick_params(length=0, colors="#53687a", labelsize=9)
            ax.grid(axis="y", color="#dce4ea", linewidth=.7)
            row = records.get(key)
            if (row and row["Error"]) or key not in curves or not curves[key].get("samples"):
                ax.set_title(label + "   /   no completed response", loc="left", fontsize=10)
                continue
            curve = curves[key]
            data = np.asarray(curve["samples"])
            avg = row["Effective"] if row else records["R/faster"]["PriorFit"]
            ax.plot(data[:, 0], data[:, 1], lw=1.6, color=("#657283", "#1a639d")[j])
            unit = f"mean pace {avg:.2f}%" if i < 2 else f"median upper turn {row['UpperTurns'][1]:.0f}%"
            ax.set_title(f"{label}    /    {unit}", loc="left", color="#415873", fontsize=10)
    fig.text(.07, .024, "Vertical scale 0–100% of travel. Mean pace uses the full fitted loop. These are simulation estimates.",
             fontsize=10, color="#415873")
    fig.savefig(folder / "continuity.png", dpi=145)
    plt.close(fig)


def blind_release(folder):
    """Pair the same wording, device and intent. Save the key separately."""
    path = folder / "release-atlas.json"
    if not path.exists():
        return
    groups = {}
    for row in load(path)["entries"] or []:
        arm, _, case = row["id"].partition("/")
        if arm in ("A", "B", "C", "BC", "T", "U") and row.get("samples"):
            groups.setdefault(case, []).append(row)
    rng = random.Random(1275)
    cases = sorted(case for case, reviews in groups.items() if len(reviews) == 2)
    rng.shuffle(cases)
    plots, key = [], []
    for i, case in enumerate(cases[:8]):
        pair = groups[case]
        rng.shuffle(pair)
        for label, row in zip("XY", pair):
            # Atlas samples are seconds. Wire events use milliseconds.
            samples = np.asarray(row["samples"])
            samples = samples[samples[:, 0] <= 6.5]
            tracks = [(samples[:, 0], samples[:, 1], False)]
            wire = [w for w in row.get("wire") or [] if w["time_ms"] <= 6500]
            if wire:
                tracks.append(([w["time_ms"]/1000 for w in wire], [w["position_percent"] for w in wire], False))
            ref = f"{i+1} {label}"
            plots.append((ref, tracks))
            key.append([ref, row["id"]])
    if plots:
        grid(folder / "blind.png", plots, 2, "Blinded comparison    first 6.5 s    commanded position and wire")
        (folder / "blind-key.json").write_text(json.dumps(key, indent=2), encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("capture", type=Path)
    root = parser.parse_args().capture
    resolution(root)
    joins(root)
    plot_motors(root)
    blind_release(root)
    plot_continuity(root)
    for folder in root.iterdir():
        if folder.is_dir():
            plot_motors(folder)
            blind_release(folder)
            plot_continuity(folder)


if __name__ == "__main__":
    main()

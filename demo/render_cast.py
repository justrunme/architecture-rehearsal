#!/usr/bin/env python3
"""Turn transcript.txt into the asciicast behind the README recording.

Every result is read from the transcript, so the picture cannot say more than the run.
The outage plays at recorded speed; the pauses between the checks are not recorded.

  python3 render_cast.py > ../docs/assets/rollout-demo.cast
  npx svg-term-cli --in ../docs/assets/rollout-demo.cast --out ../docs/assets/rollout-demo.svg \
    --window --no-cursor --padding 15
"""

import json
import re
from datetime import datetime
from pathlib import Path

TEXT = (Path(__file__).parent / "transcript.txt").read_text()
COLS, ROWS = 66, 15
BOLD, DIM, RED, GREEN = "1", "2", "31", "32"
events, clock = [], 0.0


def found(pattern: str) -> tuple[str, ...]:
    match = re.search(pattern, TEXT)
    if match is None:
        raise SystemExit(f"not in the transcript: {pattern}")
    return match.groups()


def paint(text: str, *codes: str) -> str:
    return f"\x1b[{';'.join(codes)}m{text}\x1b[0m"


def show(text: str, wait: float = 0.0, end: str = "\r\n") -> None:
    global clock
    clock += wait
    events.append([round(clock, 3), "o", text + end])


show(paint("A routine Kubernetes change adds two lines", BOLD))
for setting in ("maxUnavailable: 100%", "maxSurge: 0"):
    found(rf"\n\+ +({re.escape(setting)})")
    show("  " + paint(f"+ {setting}", GREEN), 0.4)
show("")

resources, valid = found(r"Summary: (\d+) resources found.*Valid: (\d+), Invalid: 0, Errors: 0")
found(r"(No lint errors found!)")
tests, passed = found(r"(\d+) tests, (\d+) passed, 0 warnings, 0 failures")
rules = found(r"pass: (\d+), fail: 0, warn: 0, error: 0")[0]
found(r"(deployment\.apps/api configured \(server dry run\))")
for tool, result in (
    ("kubeconform", f"{valid} of {resources} valid"),
    ("kube-linter", "no lint errors"),
    ("conftest", f"{passed} of {tests} passed"),
    ("kyverno", f"{rules} passed, 0 failed"),
    ("kubectl --dry-run", "accepted"),
):
    show(f"  {tool:<20}{paint('PASS ', GREEN, BOLD)}  {result}", 0.6)
reason = found(r"\*\*BLOCK\*\* \| high \| ([^;|]+)")[0]
found(r"(verdict=BLOCK)")
show(f"  {paint(f'{"rehearsal":<20}', BOLD)}{paint('BLOCK', RED, BOLD)}  {reason}", 1.2)
show("")

show(paint("Apply it anyway", BOLD), 2.5)
samples = [
    (datetime.strptime(time, "%H:%M:%S.%f"), int(ready))
    for time, ready in re.findall(r"^([\d:.]+) availableReplicas=\d+ readyEndpoints=(\d+)", TEXT, re.M)
]
first = samples[0][0]
before = 0.0
for at, ready in samples:
    elapsed = (at - first).total_seconds()
    if ready:
        break
    bar = paint("#" * (1 + int(elapsed * 2)), RED)
    show(f"\r  {paint('0 of 3 pods ready', RED, BOLD)}  {elapsed:4.1f} s  {bar}", elapsed - before, "")
    before = elapsed
show("", elapsed - before)
show(f"  {paint(f'{ready} of 3 pods ready', GREEN, BOLD)}  {elapsed:4.1f} s")
failed, answered = map(int, found(r"FAIL=(\d+) OK=(\d+)"))
show(f"  {failed} of {failed + answered} requests to the service failed", 0.8)
show("", 6, "")

print(json.dumps({"version": 2, "width": COLS, "height": ROWS}))
for event in events:
    print(json.dumps(event))

"""Compare frozen TSVs with two trusted local Python references. Outside CI."""
import ast
import collections
import csv
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import subprocess
import sys
import tempfile


def cube_cos(script, directory):
    # Run cube.py's own COS calculation without loading WEB, reading its
    # hardcoded tables or writing its dashboard. Replace only the two paths.
    body = ast.parse(Path(script).read_bytes(), filename=script).body
    assignments = {n.targets[0].id: i for i, n in enumerate(body)
                   if isinstance(n, ast.Assign) and isinstance(n.targets[0], ast.Name)}
    bfs = next(n for n in body if isinstance(n, ast.FunctionDef) and n.name == "bfs_up")
    block = [body[i] for i in range(assignments["C"], assignments["ok"] + 1)
             if i != assignments["L"]]
    scope = dict(csv=csv, os=os, collections=collections, re=re,
                 B=str(directory), L=str(directory / "LINKS.tsv"))
    csv.field_size_limit(10**9)
    exec(compile(ast.Module([bfs, *block], type_ignores=[]), script, "exec"), scope)
    return scope


def legacy_heads(cube):
    # cube.py reports totals only. Observe the keys visited by its own BFS
    # to reproduce the separate head probe, once per failed human start.
    rows, up = cube["C"], cube["cup"]
    heads = collections.Counter()
    for start in cube["hum"]:
        seen = set()

        def goal(key):
            seen.add(key)
            return rows[key]["seg"] == "Z0"

        if not cube["bfs_up"](up, start, goal):
            heads.update((rows[k]["seg"], k) for k in seen if not up.get(k))
    return heads


def references(ref, cube, src, links):
    rows, sha = ref["read_table"](src, ["seg", "key", "from", "to", "收否", "grade", "非作者判"])
    norm = ref["normalize"]
    edges, regular, human = {}, [], []
    for row in rows:
        if not row["收否"].startswith("收"):
            continue
        e = ref["Edge"](row["seg"], row["key"], norm(row["from"]), norm(row["to"]))
        edges[e.identity] = e
        if row["grade"] != "候选" and row["非作者判"].strip():
            regular.append(e)
        if cube["HUM"].search(row["to"]):
            human.append(e)
    root = edges[ref["ROOT_ID"]].start
    forward, reverse = ref["adjacency"](edges.values())
    walk = ref["traverse"]
    b = walk(root, forward)[0]
    a = walk(root, ref["adjacency"](regular)[0])[0]
    keys = {(cube["C"][k]["seg"], k) for k in cube["hum"]}
    cohort = [e for e in edges.values() if e.identity in keys]
    if len(cohort) != len(keys):
        raise SystemExit("cube.py and chain disagree on the source keys")

    def counts(group):
        return dict(HumanSteps=len(group), Reached=sum(e.end in b for e in group),
                    ViaPending=sum(e.end in b and e.end not in a for e in group))

    def breaks(counter):
        result = []
        for (seg, key), n in sorted(counter.items(), key=lambda item: (-item[1], item[0])):
            end = edges[seg, key].end
            result.append(dict(seg=seg, key=key, Count=n, ReachableInB=end in b,
                               ViaPending=end in b and end not in a))
        return result

    heads = collections.Counter()
    missing = []
    for e in cohort:
        if e.end not in b:
            missing.append(dict(seg=e.seg, key=e.key))
            ancestors = walk(e.end, {}, reverse)[0]
            heads.update({p.identity for v in ancestors for p in reverse.get(v, ())
                          if p.start not in reverse})
    canonical = dict(Mode="B", **counts(cohort), Unreachable=missing,
                     Breaks=breaks(heads), AllIncluded=counts(human))
    legacy = dict(LinksSHA=hashlib.sha256(links.read_bytes()).hexdigest(),
                  HumanSteps=len(cube["hum"]), ReachedZ0=cube["ok"],
                  Breaks=breaks(legacy_heads(cube)))
    return dict(Algorithm="chain-v1", SrcSHA=sha, Canonical=canonical, LegacyLinks=legacy)


def compare(actual, expected, path="report"):
    # JSON booleans must not silently compare equal to counts of zero or one.
    if type(actual) is not type(expected):
        raise SystemExit(f"{path}: expected {type(expected).__name__}, got {type(actual).__name__}")
    if isinstance(expected, dict):
        if actual.keys() != expected.keys():
            raise SystemExit(f"{path}: unexpected or missing fields {actual.keys() ^ expected.keys()}")
        for name, value in expected.items():
            compare(actual[name], value, f"{path}.{name}")
    elif isinstance(expected, list):
        if len(actual) != len(expected):
            raise SystemExit(f"{path}: expected {len(expected)} entries, got {len(actual)}")
        for i, value in enumerate(expected):
            compare(actual[i], value, f"{path}[{i}]")
    elif actual != expected:
        raise SystemExit(f"{path}: Go {actual!r}, Python {expected!r}")


def main(cli, reach, cube, source, links):
    with tempfile.TemporaryDirectory() as tmp:
        directory = Path(tmp)
        src, old = directory / "COSMOS-TIME.tsv", directory / "LINKS.tsv"
        src.write_bytes(Path(source).read_bytes())
        old.write_bytes(Path(links).read_bytes())
        actual = json.loads(subprocess.check_output([cli, "chain", "human-reach", src, "--links", old]))
        expected = references(runpy.run_path(reach), cube_cos(cube, directory), src, old)
        compare(actual, expected)
    for side, field in (("Canonical", "Reached"), ("LegacyLinks", "ReachedZ0")):
        x = actual[side]
        print(f"{side} {x[field]}/{x['HumanSteps']}, heads={len(x['Breaks'])}, "
              f"visits={sum(h['Count'] for h in x['Breaks'])}, all fields match")
    c = actual["Canonical"]
    wide = c["AllIncluded"]
    print(f"ViaPending={c['ViaPending']}, AllIncluded={wide['Reached']}/{wide['HumanSteps']} "
          f"(ViaPending={wide['ViaPending']})")
    print("Source SHA256", actual["SrcSHA"], "LINKS SHA256", actual["LegacyLinks"]["LinksSHA"])


if __name__ == "__main__":
    if len(sys.argv) != 6:
        raise SystemExit("usage: human_reach_parity.py CLI reach.py cube.py SOURCE.tsv LINKS.tsv")
    main(*sys.argv[1:])

"""Eight synthetic exports → isolated XYZE files → one private, deduplicated view.
Runs offline on Unix. The only fixture texts are created in this process.
"""
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import zipfile

SCRIPT = Path(__file__).resolve().with_name("memory_import.py")
SENTINEL = "SYNTHETIC-ONLY-山谷-2026"


def check(value, why):
    if not value:
        raise RuntimeError(why)


def samples(d):
    a = d / "personal.zip"
    node = {"message": {"author": {"role": "user"},
                        "content": {"content_type": "text", "parts": [SENTINEL]}}}
    with zipfile.ZipFile(a, "w") as z:
        z.writestr("conversations.json", json.dumps(
            [{"id": "oral", "mapping": {"q": node, "start": {"message": None}}}]))
    yield "chatgpt", a
    b = d / "assistant.json"
    b.write_text(json.dumps([{"uuid": "oral", "chat_messages": [
        {"uuid": "q", "sender": "assistant", "text": SENTINEL}]}]), "utf-8")
    yield "claude", b
    c = d / "selected.jsonl"
    c.write_text(json.dumps({"type": "event_msg", "payload": {
        "type": "user_message", "message": SENTINEL}}) + "\n", "utf-8")
    yield "codex", c
    e = d / "project.jsonl"
    e.write_text(json.dumps({"type": "assistant", "uuid": "q", "message": {
        "role": "assistant", "content": [{"type": "text", "text": SENTINEL}]}}) + "\n", "utf-8")
    yield "claude-code", e
    ds = d / "deepseek.json"
    ds.write_text(json.dumps([{"id": "oral", "mapping": {"q": {"parent": None, "message": {
        "fragments": [{"type": "REQUEST", "content": SENTINEL}]}}}}]), "utf-8")
    yield "deepseek", ds
    km = d / "kimi.json"
    km.write_text(json.dumps([{"chat_id": "oral", "messages": [
        {"id": "q", "role": "user", "content": SENTINEL}]}]), "utf-8")
    yield "kimi", km
    qw = d / "qwen.json"
    qw.write_text(json.dumps([{"id": "oral", "chat": {"history": {"messages": {
        "q": {"id": "q", "parentId": None, "role": "assistant", "content_list": [
            {"phase": "answer", "content": SENTINEL}]}}}}}]), "utf-8")
    yield "qwen", qw
    f = d / "selected.md"
    f.write_text(SENTINEL, "utf-8")
    yield "text", f


def main(d):
    exe = d / "xyz-memory"
    sp.run(["go", "build", "-o", str(exe), "./cmd/xyz-memory"], check=True)
    key, other = d / "owner.key", d / "other.key"

    def cli(*args, expected=None, refused=False):
        r = sp.run([exe, *args], capture_output=True)
        check((r.returncode != 0) == refused, "unexpected result for " + args[0])
        check(SENTINEL.encode() not in r.stdout + r.stderr, "unexpected plaintext")
        if expected is not None:
            check(r.stdout.strip() == str(expected).encode(), "wrong count")

    cli("init-key", "--key", key)
    cli("init-key", "--key", other)
    cli("init-key", "--key", key, refused=True)
    capsules = []
    for platform, f in samples(d):
        path = d / (platform + ".xyze")
        options = [sys.executable, "-IBS", str(SCRIPT), "--source", platform]
        # Same input twice inside this batch must yield one item, even with two paths.
        preview = sp.check_output([*options, f, f])
        check(json.loads(preview)["selected"] == 1 and SENTINEL.encode() not in preview, "preview")
        with sp.Popen([*options, "--emit", f, f], stdout=sp.PIPE, stderr=sp.PIPE) as src:
            result = sp.run([exe, "import", "--key", key, "--out", path], stdin=src.stdout,
                            capture_output=True)
            src.stdout.close()
            check(src.wait(timeout=10) == 0 and result.returncode == 0, "import " + platform)
            check(SENTINEL.encode() not in result.stdout + result.stderr + src.stderr.read(), "print")
        check(SENTINEL.encode() not in path.read_bytes(), "plaintext in capsule")
        cli("verify", "--key", key, "--in", path, expected=1)
        cli("verify", "--key", other, "--in", path, refused=True)
        capsules.append(path)
        print("PASS", platform, "preview=1, sealed=1, wrong-key rejected")
    total = len(capsules)
    cur = capsules[0]
    for i, f in enumerate(capsules[1:] + [capsules[0]], 2):
        merged = d / ("derived-%d.xyze" % i)
        cli("merge", "--key", key, "--in", cur, "--with", f, "--out", merged,
            expected=min(i, total))
        cur = merged
    cli("verify", "--key", key, "--in", cur, expected=total)
    cli("list", "--key", key, "--in", cur, refused=True)
    altered = bytearray(cur.read_bytes())
    altered[-1] ^= 1
    damaged = d / "altered.xyze"
    damaged.write_bytes(altered)
    cli("verify", "--key", key, "--in", damaged, refused=True)
    print("PASS %d distinct origins, duplicate reimport unchanged, edited capsule rejected" % total)


if __name__ == "__main__":
    os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix="xyz-integration-") as root:
        main(Path(root))

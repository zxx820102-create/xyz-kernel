"""Synthetic fixtures only. Run with python3 -I -S test_import.py."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
import zipfile

CLI = [sys.executable, "-I", "-S", str(Path(__file__).with_name("memory_import.py"))]
PRIVATE = "synthetic-secret-不要输出"
OMIT = "synthetic-hidden-不要读入"


def encode(obj):
    return json.dumps(obj, ensure_ascii=False).encode("utf-8")


def node(role, text, parent=None, **fields):
    return {"parent": parent, "message": {"author": {"role": role},
            "content": {"content_type": "text", "parts": [text]}, **fields}}


def conversation(text, cid="one"):
    return {"id": cid, "mapping": {"root": {"message": None}, "u": node("user", text, "root")}}


def claude(sender, text, **extras):
    return {"sender": sender, "text": text, **extras}


def codex_event(what, **fields):
    return {"type": "event_msg", "payload": {"type": what, **fields}}


def codex_message(role, content, **fields):
    return {"type": "response_item", "payload": {"type": "message", "role": role,
                                                  "content": content, **fields}}


def cc(role, content, **fields):
    return {"type": role, "message": {"role": role, "content": content}, **fields}


class Imports(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.base = Path(folder.name)

    def file(self, name, data):
        path = self.base / name
        path.write_bytes(data if isinstance(data, bytes) else encode(data))
        return path

    def lines(self, rows):
        return self.file("session.jsonl", b"\n".join(encode(row) for row in rows))

    def archive(self, entries):
        path = self.base / "export.zip"
        with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as z:
            for name, value in entries.items():
                z.writestr(name, encode(value))
        return path

    def invoke(self, source, *files, emit=True, flags=(), stdout=subprocess.PIPE):
        proc = subprocess.run(CLI + ["--source", source] + (["--emit"] if emit else []) +
                              list(flags) + list(files), stdout=stdout, stderr=subprocess.PIPE, timeout=45)
        self.assertNotIn(PRIVATE.encode(), proc.stderr)
        self.assertNotIn(OMIT.encode(), proc.stderr)
        if proc.stdout:
            self.assertNotIn(OMIT.encode(), proc.stdout)
        return proc

    def output(self, source, *files, **kwargs):
        proc = self.invoke(source, *files, **kwargs)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        data = json.loads(proc.stdout)
        stats = json.loads(proc.stderr)
        self.assertEqual(stats["bytes"], len(proc.stdout))
        self.assertEqual(stats["selected"], len(data["records"]))
        self.assertEqual(stats["unique"], sum(stats[k] for k in ("user", "assistant", "note")))
        self.assertEqual(stats["offset"] + stats["selected"], stats["next_offset"])
        self.assertEqual(stats["next_offset"] + stats["remaining"], stats["unique"])
        self.assertEqual(data["schema"], "xyz.memory.v1")
        self.assertEqual(set(data), {"schema", "records"})
        for row in data["records"]:
            self.assertEqual(set(row), {"id", "role", "text", "source", "source_sha256", "visibility"})
            self.assertRegex(row["id"], r"^[0-9a-f]{64}$")
            self.assertEqual(row["source"], source)
            self.assertEqual(row["visibility"], "private")
        return data["records"], stats

    def refusal(self, source, *files, **kwargs):
        proc = self.invoke(source, *files, **kwargs)
        self.assertNotEqual(proc.returncode, 0)
        self.assertFalse(proc.stdout)
        stats = json.loads(proc.stderr)
        self.assertEqual(stats["status"], "refused")
        return stats

    def test_dry_run_and_output_pipe(self):
        path = self.file(PRIVATE + ".md", PRIVATE.encode())
        result = self.invoke("text", path, emit=False)
        self.assertEqual(result.returncode, 0)
        self.assertNotIn(PRIVATE.encode(), result.stdout)
        self.assertEqual(json.loads(result.stdout)["note"], 1)
        with (self.base / "sink").open("wb") as sink:
            failure = self.refusal("text", path, stdout=sink)
            self.assertEqual(failure["code"], "emit_requires_pipe")
            self.assertEqual(sink.tell(), 0)
        rows, stats = self.output("text", path, path)
        self.assertEqual(rows[0]["text"], PRIVATE)
        self.assertEqual(rows[0]["role"], "note")
        self.assertEqual(rows[0]["source_sha256"], hashlib.sha256(path.read_bytes()).hexdigest())
        self.assertEqual(stats["duplicates"], 1)
        self.assertEqual(rows, self.output("text", path)[0])

    def test_chatgpt_branches_and_filters(self):
        item = conversation(PRIVATE)
        item["mapping"].update({
            "left": node("assistant", PRIVATE, "u"), "right": node("assistant", PRIVATE, "u"),
            "sys": node("system", OMIT), "tool": node("tool", OMIT),
            "analysis": node("assistant", OMIT, channel="analysis"),
            "custom": node("user", OMIT, metadata={"is_user_system_message": True}),
            "hidden": node("assistant", OMIT, metadata={"is_visually_hidden_from_conversation": True}),
            "call": node("assistant", OMIT, recipient="browser"),
            "img": node("user", None, content={"content_type": "multimodal_text",
                         "parts": [{"content_type": "image_asset_pointer", "text": OMIT}, "photo"]}),
        })
        p = self.file("g.json", [item])
        rows, stats = self.output("chatgpt", p)
        self.assertEqual([(r["role"], r["text"]) for r in rows],
                         [("user", PRIVATE), ("assistant", PRIVATE), ("assistant", PRIVATE), ("user", "photo")])
        self.assertEqual(len(set(r["id"] for r in rows)), 4)
        self.assertEqual(stats["excluded_hidden"], 4)
        self.assertEqual(stats["excluded_system_or_tool"], 2)

    def test_zip_shards_and_source_fingerprint(self):
        p = self.archive({"conversations-001.json": [conversation("b", "two")],
                          "conversations-000.json": [conversation("a")],
                          "index.html": OMIT, "files/something.json": OMIT})
        rows, stats = self.output("chatgpt", p)
        self.assertEqual(stats["json_members"], 2)
        self.assertEqual([r["text"] for r in rows], ["a", "b"])
        self.assertEqual({r["source_sha256"] for r in rows}, {hashlib.sha256(p.read_bytes()).hexdigest()})
        p = self.archive({"conversations.json": [conversation("a")]})
        self.assertEqual(self.output("chatgpt", p)[0][0]["id"], rows[0]["id"])

    def test_ambiguous_zip(self):
        valid = [conversation("ok")]
        for entries in ({"Codex/conversations.json": valid},
                        {"conversations.json": valid, "codex/conversations.json": valid},
                        {"conversations.json": valid, "conversations_1.json": valid},
                        {"conversations_1.json": valid, "conversations_3.json": valid},
                        {"conversations_1.json": valid, "conversations_01.json": valid},
                        {"conversations.json": valid, "../elsewhere": 1},
                        {"conversations.json": [conversation("a" * 350000)]},
                        {"index.html": "foo"}):
            self.refusal("chatgpt", self.archive(entries))
        self.refusal("chatgpt", self.file("bad.zip", b"not a zip"))

    def test_edited_original_keeps_both_versions(self):
        p = self.file("g1.json", conversation("version A"))
        q = self.file("g2.json", conversation("version B"))
        rows, stats = self.output("chatgpt", p, q, p)
        self.assertEqual(stats["conflicting_versions"], 1)
        self.assertEqual(stats["duplicates"], 1)
        self.assertEqual([r["text"] for r in rows], ["version A", "version B"])
        self.assertNotEqual(rows[0]["source_sha256"], rows[1]["source_sha256"])

    def test_claude_content_selection(self):
        path = self.file("cl.json", [{"uuid": "s", "chat_messages": [
            claude("human", PRIVATE, uuid="a", attachments=[{"text": OMIT}]),
            claude("assistant", OMIT, uuid="b", parent_message_uuid="a", content=[
                {"type": "thinking", "text": OMIT}, {"type": "tool_use", "text": OMIT},
                {"type": "text", "text": "answer"}]),
            claude("human", OMIT, content=[{"type": "tool_result", "text": OMIT}]),
            claude("human", "  ")]}])
        rows, stats = self.output("claude", path)
        self.assertEqual([(r["role"], r["text"]) for r in rows], [("user", PRIVATE), ("assistant", "answer")])
        self.assertEqual(stats["excluded_blank"], 1)
        self.assertEqual(stats["excluded_nontext_blocks"], 3)
        other = self.file("g.json", conversation(PRIVATE))
        self.assertNotEqual(self.output("chatgpt", other)[0][0]["id"], rows[0]["id"])

    def test_codex_events(self):
        p = self.lines([{"type": "session_meta", "payload": {"id": "s", "developer_instructions": OMIT}},
            {"type": "turn_context", "payload": {"text": OMIT}},
            codex_message("user", [{"type": "input_text", "text": PRIVATE}]),
            codex_event("user_message", message=PRIVATE),
            codex_event("agent_message", message=OMIT, phase="commentary"),
            codex_event("agent_reasoning", message=OMIT),
            {"type": "response_item", "payload": {"type": "function_call_output", "output": OMIT}},
            codex_message("assistant", [{"type": "output_text", "text": "answer"}]),
            codex_event("agent_message", message="answer", phase="final_answer")])
        rows, stats = self.output("codex", p)
        self.assertEqual([r["text"] for r in rows], [PRIVATE, "answer"])
        self.assertEqual(stats["excluded_response_mirrors"], 2)

    def test_partial_codex_events(self):
        item = lambda text: codex_message("user", [{"type": "input_text", "text": text}])
        p = self.lines([item("missing event"), codex_event("user_message", message="paired"),
                        codex_event("token_count"), item("paired"), item("paired"),
                        codex_event("agent_message", message="paired"), item("different turn"),
                        {"type": "turn_context"}, codex_event("user_message", message="different turn")])
        rows, stats = self.output("codex", p)
        self.assertEqual([r["text"] for r in rows],
                         ["missing event", "paired", "paired", "paired", "different turn", "different turn"])
        self.assertEqual(stats["excluded_response_mirrors"], 1)
        self.assertEqual(stats["assistant"], 1)
        self.assertEqual(stats["user"], 5)

    def test_codex_response_items(self):
        p = self.lines([codex_message("developer", [{"type": "input_text", "text": OMIT}]),
            codex_message("user", [{"type": "input_text", "text": "# AGENTS.md instructions\n" + OMIT},
                                   {"type": "input_text", "text": "<environment_context>\n" + OMIT},
                                   {"type": "input_text", "text": PRIVATE}, {"type": "input_image", "text": OMIT}]),
            codex_message("assistant", [{"type": "output_text", "text": OMIT}], phase="commentary"),
            codex_message("assistant", [{"type": "output_text", "text": "reply"}])])
        rows, stats = self.output("codex", p)
        self.assertEqual([r["text"] for r in rows], [PRIVATE, "reply"])
        self.assertEqual(stats["excluded_context"], 2)

    def test_claude_code(self):
        p = self.lines([{"type": "system", "content": OMIT}, cc("user", PRIVATE),
            cc("user", OMIT, isMeta=True), cc("user", OMIT, isSidechain=True),
            cc("user", "prefix <system-reminder>" + OMIT), cc("user", [{"type": "tool_result", "content": OMIT}]),
            cc("assistant", [{"type": "thinking", "thinking": OMIT}, {"type": "tool_use", "text": OMIT},
                             {"type": "text", "text": "reply"}])])
        rows, _ = self.output("claude-code", p)
        self.assertEqual([r["text"] for r in rows], [PRIVATE, "reply"])
        p = self.lines([cc("user", "ok"), {"type": "assistant", "message": {"role": "user", "content": OMIT}}])
        self.refusal("claude-code", p)

    def test_no_partial_output_or_sensitive_diagnostics(self):
        ok = self.file("first.json", conversation(PRIVATE))
        for bad in (b'{"x":1,"x":2}', b'[NaN]', b'[1e999]', b'\xff', b'[]', b'{"mapping":[]}',
                    b'[', b'{"chat_messages":[],"mapping":{}}',
                    encode({"mapping": {"a": node("untrusted", PRIVATE)}}),
                    encode({"mapping": {"a": node("user", {"type": "text", "content_type": "image", "text": OMIT})}}),
                    encode({"mapping": {"a": node("user", "ok"), "b": node("user", {"type": "unknown"})}})):
            self.refusal("chatgpt", ok, self.file(PRIVATE + ".json", bad))
        self.refusal("claude", ok)
        self.refusal("codex", self.lines([{"type": "unknown", "body": PRIVATE}]))
        self.refusal("claude-code", self.lines([{"type": "system", "body": PRIVATE}]))
        self.refusal("text", self.file("note.txt", b"\x00bad"))
        self.refusal("text", self.file("huge.md", b"x" * (512 * 1024 + 1)))
        symlink = self.base / "link.json"
        symlink.symlink_to(ok)
        self.refusal("chatgpt", symlink)

    def test_batches_use_unique_positions(self):
        p = self.file("many.json", {"uuid": "a", "chat_messages": [
            claude("human" if i % 2 else "assistant", str(i)) for i in range(20001)]})
        stats = self.refusal("claude", p, emit=False)
        self.assertEqual(stats["unique"], 20001)
        self.assertEqual(stats["code"], "batch_too_large_use_offset_and_limit")
        rows, stats = self.output("claude", p, flags=("--offset", "19998", "--limit", "2"))
        self.assertEqual([r["text"] for r in rows], ["19998", "19999"])
        self.assertEqual(stats["selected_assistant"], 1)
        self.assertEqual(stats["selected_user"], 1)
        self.assertEqual(stats["remaining"], 1)
        last, tail = self.output("claude", p, flags=("--offset", str(stats["next_offset"]), "--limit", "2"))
        self.assertEqual(last[0]["text"], "20000")
        self.assertEqual(tail["remaining"], 0)
        self.refusal("claude", p, flags=("--offset", "20001"))
        self.refusal("claude", p, flags=("--limit", "0"))

    def test_batch_byte_limit(self):
        # The JSON output escapes each control character to six bytes.
        p = self.file("many.json", {"chat_messages": [claude("human", "\x01" * 500000)] * 12})
        stats = self.refusal("claude", p)
        self.assertEqual(stats["code"], "batch_too_large_use_offset_and_limit")
        self.assertEqual(stats["unique"], 12)

    def test_deepseek_fragments_zip_and_filters(self):
        conv = {
            "id": "ds-1",
            "mapping": {
                "root": {"parent": None, "message": None},
                "n1": {"parent": "root", "message": {"fragments": [
                    {"type": "REQUEST", "content": PRIVATE},
                ]}},
                "n2": {"parent": "n1", "message": {"fragments": [
                    {"type": "THINK", "content": OMIT},
                    {"type": "SEARCH", "content": OMIT},
                    {"type": "RESPONSE", "content": "deepseek-reply"},
                ]}},
                "n3": {"parent": "n2", "message": {"role": "system", "content": OMIT}},
                "n4": {"parent": "n3", "message": {"role": "assistant", "content": "plain-reply"}},
            },
        }
        p = self.file("ds.json", [conv])
        dry = self.invoke("deepseek", p, emit=False)
        self.assertEqual(dry.returncode, 0)
        self.assertNotIn(PRIVATE.encode(), dry.stdout)
        self.assertEqual(json.loads(dry.stdout)["unique"], 3)
        rows, stats = self.output("deepseek", p, p)
        self.assertEqual([(r["role"], r["text"]) for r in rows],
                         [("user", PRIVATE), ("assistant", "deepseek-reply"), ("assistant", "plain-reply")])
        self.assertEqual(stats["excluded_nontext_blocks"], 4)
        self.assertEqual(stats["excluded_system_or_tool"], 2)
        self.assertEqual(stats["duplicates"], 3)
        z = self.archive({"conversations.json": [conv]})
        self.assertEqual([r["id"] for r in self.output("deepseek", z)[0]], [r["id"] for r in rows])
        # Reject ChatGPT-shaped payload passed to --source deepseek and unknown fragment types.
        self.refusal("deepseek", self.file("cg.json", [conversation(PRIVATE)]))
        self.refusal("deepseek", self.file("bad_frag.json", [{"id": "ds-bad", "mapping": {
            "n1": {"parent": None, "message": {"fragments": [{"type": "UNKNOWN", "content": OMIT}]}}
        }}]))
        self.refusal("deepseek", self.file("broken.json", b"{not-json"))

    def test_kimi_roles_blocks_and_dedup(self):
        conv = {
            "chat_id": "kimi-1",
            "messages": [
                {"id": "m0", "role": "system", "content": OMIT},
                {"id": "m1", "role": "human", "content": PRIVATE},
                {"id": "m2", "parent_id": "m1", "role": "model", "blocks": [
                    {"type": "think", "text": OMIT},
                    {"type": "web_search", "text": OMIT},
                    {"type": "text", "text": "kimi-answer"},
                ]},
                {"id": "m3", "role": "assistant", "content": "   "},
            ],
        }
        p = self.file("kimi.json", [conv])
        dry = self.invoke("kimi", p, emit=False)
        self.assertEqual(dry.returncode, 0)
        self.assertNotIn(PRIVATE.encode(), dry.stdout)
        rows, stats = self.output("kimi", p, p)
        self.assertEqual([(r["role"], r["text"]) for r in rows],
                         [("user", PRIVATE), ("assistant", "kimi-answer")])
        self.assertEqual(stats["excluded_system_or_tool"], 2)
        self.assertEqual(stats["excluded_nontext_blocks"], 4)
        self.assertEqual(stats["excluded_blank"], 2)
        self.assertEqual(stats["duplicates"], 2)
        # Fail-closed on unsupported role, ambiguous content+blocks, mixed schema, or malformed JSON.
        self.refusal("kimi", self.file("bad_role.json", {"id": "k", "messages": [{"role": "alien", "content": PRIVATE}]}))
        self.refusal("kimi", self.file("ambig.json", {"id": "k", "messages": [
            {"role": "user", "content": PRIVATE, "blocks": [{"type": "text", "text": PRIVATE}]}
        ]}))
        self.refusal("kimi", self.file("mixed.json", [conversation(PRIVATE)]))
        self.refusal("kimi", self.file("broken.json", b"["))

    def test_qwen_history_and_content_list(self):
        conv_history = {
            "id": "qwen-1",
            "chat": {
                "history": {
                    "messages": {
                        "q1": {"id": "q1", "parentId": None, "role": "user", "content": PRIVATE},
                        "q2": {"id": "q2", "parentId": "q1", "role": "assistant", "content_list": [
                            {"phase": "think", "content": OMIT},
                            {"phase": "web_search", "content": OMIT},
                            {"phase": "answer", "content": "qwen-answer"},
                        ]},
                        "q3": {"id": "q3", "parentId": "q2", "role": "tool", "content": OMIT},
                    }
                }
            },
        }
        conv_flat = {
            "id": "qwen-2",
            "messages": [
                {"msg_id": "f1", "role": "human", "content": "flat-q"},
                {"msg_id": "f2", "parent_id": "f1", "role": "model", "content": [
                    {"type": "reasoning", "text": OMIT},
                    {"type": "text", "text": "flat-a"},
                ]},
            ],
        }
        p = self.file("qwen.json", [conv_history, conv_flat])
        dry = self.invoke("qwen", p, emit=False)
        self.assertEqual(dry.returncode, 0)
        self.assertNotIn(PRIVATE.encode(), dry.stdout)
        rows, stats = self.output("qwen", p, p)
        self.assertEqual([(r["role"], r["text"]) for r in rows],
                         [("user", PRIVATE), ("assistant", "qwen-answer"),
                          ("user", "flat-q"), ("assistant", "flat-a")])
        self.assertEqual(stats["excluded_nontext_blocks"], 6)
        self.assertEqual(stats["excluded_system_or_tool"], 2)
        self.assertEqual(stats["duplicates"], 4)
        # Provenance: same text across deepseek/kimi/qwen gets distinct IDs.
        ds_p = self.file("same_ds.json", [{"id": "s1", "mapping": {"n1": {"parent": None, "message": {"role": "user", "content": PRIVATE}}}}])
        km_p = self.file("same_km.json", [{"id": "s1", "messages": [{"id": "n1", "role": "user", "content": PRIVATE}]}])
        qw_p = self.file("same_qw.json", [{"id": "s1", "messages": [{"id": "n1", "role": "user", "content": PRIVATE}]}])
        ids = {self.output(s, path)[0][0]["id"] for s, path in (("deepseek", ds_p), ("kimi", km_p), ("qwen", qw_p))}
        self.assertEqual(len(ids), 3)
        # Fail-closed on unknown phase, unknown role, or malformed JSON.
        self.refusal("qwen", self.file("bad_phase.json", [{"id": "q", "messages": [
            {"role": "assistant", "content_list": [{"phase": "mystery", "content": OMIT}]}
        ]}]))
        self.refusal("qwen", self.file("bad_role.json", [{"id": "q", "messages": [{"role": "unknown", "content": PRIVATE}]}]))
        self.refusal("qwen", self.file("broken.json", b'{"x":1,"x":2}'))


if __name__ == "__main__":
    unittest.main(verbosity=2)

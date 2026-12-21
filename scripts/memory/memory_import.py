#!/usr/bin/env python3
"""Explicitly selected local exports -> xyz.memory.v1. Python 3.9+, stdlib only."""
import argparse
import collections
import hashlib
import json
import math
import os
import re
import stat
import struct
import sys
import zipfile

MIB = 1 << 20
MAX_ARCHIVE = 2 * 1024 * MIB
MAX_INPUT = 128 * MIB
MAX_DOCUMENT = 64 * MIB
MAX_LINE = 4 * MIB
MAX_TEXT = 512 * 1024
MAX_OUTPUT = 32 * MIB
MAX_BATCH = 20000
MAX_RECORDS = 200000
SCHEMA = "xyz.memory.v1"
SOURCES = ("chatgpt", "claude", "codex", "claude-code", "deepseek", "kimi", "qwen", "text")
FILE_TYPES = {"chatgpt": (".json", ".zip"), "claude": (".json",),
              "codex": (".jsonl",), "claude-code": (".jsonl",),
              "deepseek": (".json", ".zip"), "kimi": (".json",), "qwen": (".json",),
              "text": (".txt", ".md")}
CONVERSATIONS = re.compile(r"conversations(?:[-_](\d{1,8}))?\.json", re.ASCII)


class Refused(ValueError):
    """Use only constant, non-private error codes."""


def require(condition, code="unsupported_shape"):
    if not condition:
        raise Refused(code)


def canonical(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False).encode("utf-8")


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def unique_pairs(pairs):
    obj = {}
    for key, value in pairs:
        require(key not in obj, "duplicate_json_key")
        obj[key] = value
    return obj


def reject_constant(_):
    raise Refused("nonfinite_number")


def number(s):
    require(len(s) <= 96, "long_number")
    value = float(s)
    require(math.isfinite(value), "nonfinite_number")
    return value


def parse_json(data):
    require(len(data) <= MAX_DOCUMENT, "document_limit")
    # Bound allocation before constructing Python dictionaries and lists.
    require(sum(data.count(c) for c in (b"{", b"[", b",")) <= 2500000, "json_complexity")
    return json.loads(data.decode("utf-8-sig", "strict"), object_pairs_hook=unique_pairs,
                      parse_constant=reject_constant, parse_float=number,
                      parse_int=lambda s: int(s) if len(s) <= 96 else reject_constant(s))


def obj(item):
    require(isinstance(item, dict))
    return item


def label(value, default=None):
    if value is None and default is not None:
        return default
    require(isinstance(value, str) and value.strip() and len(value) <= 1024, "invalid_identifier")
    return value


def opened(path):
    require(stat.S_ISREG(os.lstat(path).st_mode), "select_regular_file")
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    flags |= getattr(os, "O_BINARY", 0)
    return os.fdopen(os.open(path, flags), "rb")


def stamp(f):
    s = os.fstat(f.fileno())
    require(stat.S_ISREG(s.st_mode), "select_regular_file")
    return s.st_size, s.st_mtime_ns, s.st_ctime_ns


def hash_file(f, size):
    hasher = hashlib.sha256()
    left = size
    while left:
        part = f.read(min(left, MIB))
        require(part, "file_changed")
        hasher.update(part)
        left -= len(part)
    require(not f.read(1), "file_changed")
    f.seek(0)
    return hasher.hexdigest()


def zip_members(f, size, allowance):
    # Restrict the central directory before creating ZipInfo objects. Single disk,
    # no ZIP64 or archive comment. Read only selected root JSON, never extract.
    require(size >= 22, "unsupported_zip")
    f.seek(-22, os.SEEK_END)
    sig, disk, start, here, count, length, pos, comment = struct.unpack("<4s4H2LH", f.read(22))
    require(sig == b"PK\x05\x06" and not disk and not start and not comment and
            0 < count == here <= 20000 and length <= 4 * MIB and pos + length == size - 22,
            "unsupported_zip")
    f.seek(0)
    with zipfile.ZipFile(f) as z:
        selected = {}
        names = set()
        require(len(z.infolist()) == count, "invalid_zip")
        for info in z.infolist():
            name = info.orig_filename
            require(name == info.filename and "\\" not in name and ":" not in name and
                    not name.startswith("/") and not any(p in ("", ".", "..") for p in name.rstrip("/").split("/")),
                    "unsafe_zip_name")
            require(name.casefold() not in names, "duplicate_zip_name")
            names.add(name.casefold())
            match = CONVERSATIONS.fullmatch(name)
            if not match:
                base = name.rsplit("/", 1)[-1].casefold()
                require(not (base.startswith("conversations") and base.endswith(".json")), "ambiguous_zip_layout")
                continue
            key = -1 if match[1] is None else int(match[1])
            require(key not in selected and not info.flag_bits & 1 and
                    stat.S_IFMT(info.external_attr >> 16) in (0, stat.S_IFREG) and
                    info.compress_type in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED), "unsupported_zip_member")
            require(0 < info.file_size <= MAX_DOCUMENT and info.file_size <= allowance and
                    info.file_size <= 200 * max(1, info.compress_size), "zip_size_limit")
            allowance -= info.file_size
            selected[key] = info
        keys = sorted(selected)
        require(keys and keys[0] in (-1, 0, 1) and (keys[0] != -1 or len(keys) == 1) and
                keys[-1] - keys[0] + 1 == len(keys), "ambiguous_or_missing_conversations")
        for key in keys:
            info = selected[key]
            with z.open(info) as member:
                data = member.read(info.file_size + 1)
                require(len(data) == info.file_size, "zip_length")
                yield info.filename, data


SKIP_ROLE = {"system", "developer", "tool", "function", "critic", "model_editable_context"}
NON_TEXT = {
    "tool_use", "tool_result", "server_tool_use", "web_search_tool_result", "web_fetch_tool_result",
    "code_execution_tool_result", "bash_code_execution_tool_result", "text_editor_code_execution_tool_result",
    "mcp_tool_use", "mcp_tool_result", "computer_use", "thinking", "redacted_thinking", "reasoning",
    "analysis", "summary", "image", "image_asset_pointer", "audio", "audio_asset_pointer", "video",
    "video_asset_pointer", "file", "document", "attachment", "input_image", "input_file", "output_image",
    "tool_reference", "citation", "knowledge", "web_search", "code", "execution_output",
    "model_editable_context", "user_editable_context", "system_error", "thoughts", "reasoning_recap",
    "think", "search", "web_search_call", "function_call", "reasoning_content",
    "tether_browsing_display", "tether_quote", "computer_output", "audio_transcription", "real_time_user_audio_video_asset_pointer"
}
INJECTED = re.compile(
    r"(?im)(?:^\s*#\s*(?:AGENTS\.md instructions|environment context)|"
    r"<(?:environment_context|instructions|system[-_]reminder|permissions instructions|"
    r"local-command-[\w-]+|command-(?:name|message|args)|task-notification|"
    r"ide_[\w-]+|user_instructions|skills_instructions|turn_aborted|subagent_notification|"
    r"uploaded_file|attached_files|file_attachment|tool_result|thinking|think)(?:\s|>|/))"
)


class Importer:
    def __init__(self, source, offset=0, limit=None):
        self.source = source
        self.offset = offset
        self.limit = limit
        self.stats = collections.Counter()
        self.records = []
        self.keys = set()
        self.positions = set()
        self.fingerprint = ""
        self.total_bytes = 0
        self.batch_bytes = len(canonical({"schema": SCHEMA, "records": []})) + 1

    def skip(self, kind):
        self.stats["excluded_" + kind] += 1

    def add(self, where, role, text):
        require(role in ("user", "assistant", "note") and isinstance(text, str))
        if not text.strip():
            self.skip("blank")
            return
        if role != "note" and INJECTED.search(text):
            self.skip("context")
            return
        require("\x00" not in text and len(text.encode("utf-8")) <= MAX_TEXT, "invalid_or_large_text")
        location = [SCHEMA, self.source, where, role]
        pos = digest(canonical(location))
        record_id = digest(canonical(location + [text]))
        if record_id in self.keys:
            self.stats["duplicates"] += 1
            return
        if pos in self.positions:
            self.stats["conflicting_versions"] += 1
        self.positions.add(pos)
        self.keys.add(record_id)
        require(len(self.keys) <= MAX_RECORDS, "record_input_limit")
        self.stats[role] += 1
        if len(self.keys) <= self.offset or (self.limit is not None and len(self.keys) > self.offset + self.limit):
            return
        row = {"id": record_id, "source": self.source, "source_sha256": self.fingerprint,
               "role": role, "text": text, "visibility": "private"}
        self.batch_bytes += len(canonical(row)) + bool(self.records)
        if self.batch_bytes <= MAX_OUTPUT and len(self.records) < MAX_BATCH:
            self.records.append(row)

    def blocks(self, where, role, parts, allowed, allow_strings=False):
        require(isinstance(parts, list))
        for index, part in enumerate(parts):
            if isinstance(part, str) and allow_strings:
                text = part
            else:
                block = obj(part)
                tag = block.get("type", block.get("content_type"))
                require(block.get("content_type", tag) == tag, "ambiguous_block")
                if tag in NON_TEXT:
                    self.skip("nontext_blocks")
                    continue
                require(tag in allowed, "unsupported_block")
                text = block.get("text")
            self.add(where + [index], role, text)

    def chatgpt(self, conversation, fallback):
        require("chat_messages" not in conversation, "mixed_schema")
        cid = label(conversation.get("conversation_id") or conversation.get("id"), fallback)
        mapping = obj(conversation.get("mapping"))
        for node_id, node in mapping.items():
            where = [cid, label(node_id), label(obj(node).get("parent"), "")]
            require("message" in node, "missing_message")
            msg = node.get("message")
            if msg is None:
                self.skip("placeholder")
                continue
            role = obj(obj(msg).get("author")).get("role")
            if role in SKIP_ROLE:
                self.skip("system_or_tool")
                continue
            require(role in ("user", "assistant"), "unsupported_role")
            meta = obj(msg["metadata"]) if msg.get("metadata") is not None else {}
            if (msg.get("recipient") not in ("all", None) or msg.get("channel") not in ("final", None) or
                    any(meta.get(k) for k in ("is_visually_hidden_from_conversation", "is_user_system_message",
                                              "is_hidden", "is_system_message", "is_tool_result"))):
                self.skip("hidden")
                continue
            content = obj(msg.get("content"))
            kind = content.get("content_type")
            require(content.get("type", kind) == kind, "ambiguous_block")
            if kind in NON_TEXT:
                self.skip("nontext_messages")
                continue
            require(kind in ("text", "multimodal_text"), "unsupported_content")
            self.blocks(where, role, content.get("parts"), {"text"}, True)

    def claude(self, conversation, fallback):
        require("mapping" not in conversation, "mixed_schema")
        cid = label(conversation.get("uuid"), fallback)
        messages = conversation.get("chat_messages")
        require(isinstance(messages, list))
        for i, msg in enumerate(messages):
            sender = obj(msg).get("sender")
            if sender in SKIP_ROLE:
                self.skip("system_or_tool")
                continue
            require(sender in ("human", "assistant"), "unsupported_role")
            role = "user" if sender == "human" else "assistant"
            where = [cid, label(msg.get("uuid"), i), label(msg.get("parent_message_uuid"), "")]
            require("content" in msg or "text" in msg, "missing_content")
            if msg.get("content") is not None and msg.get("content") != []:
                self.blocks(where, role, msg["content"], {"text"})
            else:
                self.add(where + [0], role, msg.get("text", ""))

    def normalize_role(self, raw):
        if raw in SKIP_ROLE:
            self.skip("system_or_tool")
            return None
        mapped = {"user": "user", "human": "user", "assistant": "assistant", "model": "assistant"}.get(raw)
        require(mapped is not None, "unsupported_role")
        return mapped

    def structured_blocks(self, where, role, parts, allowed):
        require(isinstance(parts, list))
        for index, part in enumerate(parts):
            block = obj(part)
            tag = block.get("type", block.get("phase", block.get("content_type")))
            require(isinstance(tag, str), "unsupported_block")
            low = tag.lower()
            if low in NON_TEXT:
                self.skip("nontext_blocks")
                continue
            require(low in allowed, "unsupported_block")
            text = block.get("text") if "text" in block else block.get("content")
            self.add(where + [index], role, text)

    def deepseek(self, conversation, fallback):
        require("chat_messages" not in conversation, "mixed_schema")
        cid = label(conversation.get("id") or conversation.get("conversation_id"), fallback)
        mapping = obj(conversation.get("mapping"))
        for node_id, node in mapping.items():
            where = [cid, label(node_id), label(obj(node).get("parent"), "")]
            require("message" in node, "missing_message")
            msg = node.get("message")
            if msg is None:
                self.skip("placeholder")
                continue
            msg = obj(msg)
            require("author" not in msg, "mixed_schema")
            if "fragments" in msg and msg["fragments"] is not None:
                frags = msg["fragments"]
                require(isinstance(frags, list))
                for idx, frag in enumerate(frags):
                    fobj = obj(frag)
                    ftype = fobj.get("type")
                    require(isinstance(ftype, str), "unsupported_block")
                    upper = ftype.upper()
                    if upper in ("THINK", "THINKING", "SEARCH", "REASONING", "TOOL", "FUNCTION"):
                        self.skip("nontext_blocks")
                        continue
                    require(upper in ("REQUEST", "RESPONSE"), "unsupported_block")
                    role = "user" if upper == "REQUEST" else "assistant"
                    self.add(where + [idx], role, fobj.get("content"))
            else:
                role = self.normalize_role(msg.get("role"))
                if role is None:
                    continue
                content = msg.get("content")
                if isinstance(content, str):
                    self.add(where + [0], role, content)
                else:
                    self.structured_blocks(where, role, content, {"text", "answer"})

    def kimi(self, conversation, fallback):
        require("mapping" not in conversation and "chat_messages" not in conversation, "mixed_schema")
        cid = label(conversation.get("id") or conversation.get("chat_id") or conversation.get("conversation_id"), fallback)
        messages = conversation.get("messages")
        require(isinstance(messages, list))
        for i, raw_msg in enumerate(messages):
            msg = obj(raw_msg)
            role = self.normalize_role(msg.get("role"))
            if role is None:
                continue
            where = [cid, label(msg.get("id") or msg.get("message_id"), i), label(msg.get("parent_id"), "")]
            require("content" in msg or "blocks" in msg, "missing_content")
            has_content = msg.get("content") is not None and msg.get("content") != []
            has_blocks = msg.get("blocks") is not None and msg.get("blocks") != []
            require(not (has_content and has_blocks), "ambiguous_block")
            if has_blocks:
                self.structured_blocks(where, role, msg["blocks"], {"text"})
            elif isinstance(msg.get("content"), str):
                self.add(where + [0], role, msg["content"])
            elif isinstance(msg.get("content"), list):
                self.structured_blocks(where, role, msg["content"], {"text"})
            else:
                self.skip("blank")

    def qwen(self, conversation, fallback):
        require("chat_messages" not in conversation and "mapping" not in conversation, "mixed_schema")
        cid = label(conversation.get("id") or conversation.get("chat_id") or conversation.get("conversation_id"), fallback)
        if "chat" in conversation and isinstance(conversation["chat"], dict):
            chat = obj(conversation["chat"])
            if "history" in chat and isinstance(chat["history"], dict) and "messages" in chat["history"]:
                pairs = list(obj(chat["history"]["messages"]).items())
            else:
                msgs = chat.get("messages")
                require(isinstance(msgs, list))
                pairs = list(enumerate(msgs))
        else:
            msgs = conversation.get("messages")
            require(isinstance(msgs, list))
            pairs = list(enumerate(msgs))
        for key, raw_msg in pairs:
            msg = obj(raw_msg)
            role = self.normalize_role(msg.get("role"))
            if role is None:
                continue
            where = [cid, label(msg.get("id") or msg.get("msg_id"), key),
                     label(msg.get("parentId") or msg.get("parent_id"), "")]
            require("content_list" in msg or "content" in msg, "missing_content")
            has_cl = msg.get("content_list") is not None and msg.get("content_list") != []
            if has_cl:
                self.structured_blocks(where, role, msg["content_list"], {"text", "answer"})
            elif isinstance(msg.get("content"), str):
                self.add(where + [0], role, msg["content"])
            elif isinstance(msg.get("content"), list):
                self.structured_blocks(where, role, msg["content"], {"text", "answer"})
            else:
                self.skip("blank")

    def conversations(self, data, name):
        items = parse_json(data)
        if isinstance(items, dict):
            items = [items]
        require(isinstance(items, list), "unsupported_export")
        handlers = {
            "chatgpt": self.chatgpt,
            "claude": self.claude,
            "deepseek": self.deepseek,
            "kimi": self.kimi,
            "qwen": self.qwen,
        }
        handler = handlers[self.source]
        for i, item in enumerate(items):
            self.stats["conversations"] += 1
            fallback = [self.fingerprint, name, i]
            handler(obj(item), fallback)

    def claude_code(self, row, line):
        tag = row.get("type")
        if tag in ("system", "progress", "file-history-snapshot", "queue-operation", "summary",
                   "last-prompt", "attachment", "pr-link", "agent-name", "custom-title", "ai-title",
                   "agent-color", "permission-mode", "worktree-state", "compact-boundary", "tool",
                   "mode", "bridge-ack", "agent-setting", "attribution-snapshot"):
            self.skip("events")
            return
        require(tag in ("user", "assistant"), "unsupported_jsonl_record")
        if any(row.get(k) for k in ("isMeta", "isSidechain", "isCompactSummary", "isApiErrorMessage",
                                     "toolUseResult", "isVisibleInTranscriptOnly")):
            self.skip("context")
            return
        msg = obj(row.get("message"))
        require(msg.get("role") == tag, "role_mismatch")
        where = [label(row.get("sessionId"), self.fingerprint),
                 label(row.get("uuid"), line), label(row.get("parentUuid"), "")]
        if isinstance(msg.get("content"), str):
            self.add(where + [0], tag, msg["content"])
        else:
            self.blocks(where, tag, msg.get("content"), {"text"})

    def jsonl(self, file, size):
        session = self.fingerprint
        mirrors = set()
        if self.source == "codex":
            session, mirrors = codex_index(file, size, session)
            file.seek(0)
        for line, row in read_lines(file, size):
            self.stats["jsonl_rows"] += 1
            if self.source == "claude-code":
                self.claude_code(row, line)
                continue
            tag = row.get("type")
            if tag in ("session_meta", "turn_context", "compacted"):
                self.skip("events")
                continue
            require(tag in ("event_msg", "response_item"), "unsupported_jsonl_record")
            p = obj(row.get("payload"))
            where = [session, tag, label(p.get("id"), line), label(p.get("parent_id"), "")]
            if tag == "event_msg":
                role = codex_event_role(p)
                if role:
                    self.add(where + [0], role, p.get("message"))
                else:
                    self.skip("events")
                continue
            require(isinstance(p.get("type"), str), "unsupported_response")
            if p["type"] != "message":
                self.skip("tool_or_reasoning")
                continue
            role = p.get("role")
            if role in SKIP_ROLE:
                self.skip("system_or_tool")
                continue
            require(role in ("user", "assistant"), "unsupported_role")
            if not codex_final(p):
                self.skip("hidden")
                continue
            if line in mirrors:
                self.skip("response_mirrors")
                continue
            allowed = {"input_text"} if role == "user" else {"output_text"}
            self.blocks(where, role, p.get("content"), allowed)

    def file(self, path):
        ext = os.path.splitext(path)[1].lower()
        require(ext in FILE_TYPES[self.source], "wrong_file_type")
        with opened(path) as f:
            before = stamp(f)
            size = before[0]
            require(0 < size <= MAX_ARCHIVE, "input_size")
            if ext != ".zip":
                require(size <= MAX_INPUT - self.total_bytes, "aggregate_input_limit")
            self.fingerprint = hash_file(f, size)
            previous_count = sum(self.stats.get(k, 0) for k in ("user", "assistant", "note", "duplicates"))
            if ext == ".zip":
                for name, data in zip_members(f, size, MAX_INPUT - self.total_bytes):
                    self.total_bytes += len(data)
                    self.stats["json_members"] += 1
                    self.conversations(data, name)
            else:
                self.total_bytes += size
                if self.source == "text":
                    require(size <= MAX_TEXT + 3, "note_too_large")
                    self.add([self.fingerprint, 0], "note", f.read(size).decode("utf-8-sig"))
                elif ext == ".jsonl":
                    self.jsonl(f, size)
                else:
                    require(size <= MAX_DOCUMENT, "document_limit")
                    self.conversations(f.read(size), "")
            require(stamp(f) == before, "file_changed")
            after_count = sum(self.stats.get(k, 0) for k in ("user", "assistant", "note", "duplicates"))
            require(after_count > previous_count, "no_visible_text_in_file")
            self.stats["files"] += 1

    def finish(self):
        unique = len(self.keys)
        count = unique - self.offset
        if self.limit is not None:
            count = min(self.limit, count)
        self.stats.update({"unique": unique, "offset": self.offset, "selected": max(0, count),
                           "user": 0, "assistant": 0, "note": 0, "duplicates": 0})
        require(count > 0, "empty_selection")
        require(count <= MAX_BATCH and self.batch_bytes <= MAX_OUTPUT, "batch_too_large_use_offset_and_limit")
        require(count == len(self.records), "batch_incomplete")
        self.stats["next_offset"] = self.offset + count
        self.stats["remaining"] = unique - self.offset - count
        self.stats["bytes"] = self.batch_bytes
        for role in ("user", "assistant", "note"):
            self.stats["selected_" + role] = sum(row["role"] == role for row in self.records)


def read_lines(file, size):
    used = line = 0
    while used < size:
        raw = file.readline(MAX_LINE + 1)
        require(0 < len(raw) <= MAX_LINE and used + len(raw) <= size, "jsonl_size")
        line += 1
        used += len(raw)
        if raw.strip():
            yield line, obj(parse_json(raw))


def codex_index(file, size, session):
    """Match one response to one adjacent, identical event, in either order."""
    found_meta = False
    mirrors = set()
    previous = None
    for line, row in read_lines(file, size):
        tag = row.get("type")
        if tag == "session_meta":
            require(not found_meta, "multiple_sessions")
            found_meta = True
            session = label(obj(row.get("payload")).get("id"), session)
            continue
        if tag == "turn_context":
            previous = None
            continue
        if tag not in ("response_item", "event_msg"):
            continue
        p = obj(row.get("payload"))
        if tag == "event_msg":
            if p.get("type") in ("task_started", "task_complete", "turn_started", "turn_complete"):
                previous = None
            role = codex_event_role(p)
            if not role:
                continue
            text = p.get("message")
        else:
            if p.get("type") != "message" or not codex_final(p):
                continue
            role = p.get("role")
            if role not in ("user", "assistant"):
                continue
            blocks = p.get("content")
            if not isinstance(blocks, list) or len(blocks) != 1:
                previous = None
                continue
            block = obj(blocks[0])
            expected = "input_text" if role == "user" else "output_text"
            if block.get("type") != expected or block.get("content_type", expected) != expected:
                previous = None
                continue
            text = block.get("text")
        require(isinstance(text, str))
        signature = digest(canonical([role, text, p.get("parent_id")]))
        if previous and previous[0] != tag and previous[1] == signature:
            mirrors.add(line if tag == "response_item" else previous[2])
            previous = None
        else:
            previous = (tag, signature, line)
    return session, mirrors


def codex_final(p):
    return p.get("phase") in (None, "final_answer", "final") and p.get("channel") in (None, "final") and p.get("recipient") in (None, "all")


def codex_event_role(p):
    require(isinstance(p.get("type"), str), "unsupported_event")
    if not codex_final(p):
        return None
    return {"user_message": "user", "agent_message": "assistant"}.get(p["type"])


class SilentParser(argparse.ArgumentParser):
    def error(self, message):
        self.print_usage(sys.stderr)
        self.exit(2, "invalid arguments\n")


def main():
    parser = SilentParser(allow_abbrev=False)
    parser.add_argument("--source", choices=SOURCES, required=True)
    parser.add_argument("--emit", action="store_true", help="write one private JSON object to an OS pipe")
    parser.add_argument("--offset", default=0, type=int, help="skip N unique records")
    parser.add_argument("--limit", type=int, help="explicit batch size up to 20000")
    parser.add_argument("files", nargs="+")
    args = parser.parse_args()
    importer = Importer(args.source, args.offset, args.limit)
    try:
        require(len(args.files) <= 64, "file_count_limit")
        require(0 <= args.offset < MAX_RECORDS and (args.limit is None or 0 < args.limit <= MAX_BATCH),
                "invalid_offset_or_limit")
        if args.emit:
            require(not sys.stdout.isatty() and stat.S_ISFIFO(os.fstat(sys.stdout.fileno()).st_mode),
                    "emit_requires_pipe")
        for path in args.files:
            importer.file(path)
        importer.finish()
        if args.emit:
            data = canonical({"schema": SCHEMA, "records": importer.records}) + b"\n"
            require(len(data) == importer.batch_bytes, "size_mismatch")
            sys.stdout.buffer.write(data)
            sys.stdout.buffer.flush()
        print(json.dumps({"status": "ok", **importer.stats}, sort_keys=True), file=sys.stderr if args.emit else sys.stdout)
        return 0
    except Exception as exc:
        code = str(exc) if isinstance(exc, Refused) else "invalid_or_unreadable_input"
        print(json.dumps({"status": "refused", "code": code, **importer.stats}, sort_keys=True), file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())

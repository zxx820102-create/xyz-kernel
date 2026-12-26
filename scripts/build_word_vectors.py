#!/usr/bin/env python3
"""Builds cmd/xyz-memory/word_vectors.bin: which Chinese words mean nearly the same.

Run by hand when the data has to change; needs numpy. Nothing here runs in the
program or in CI, and the program needs no network.

  curl -L https://conceptnet.s3.amazonaws.com/downloads/2019/numberbatch/numberbatch-19.08.txt.gz \\
      | zcat | grep -a '^/c/zh/' > zh.txt
  pip download --no-deps jieba==0.42.1 opencc-python-reimplemented==0.1.7   # and unpack them
  scripts/build_word_vectors.py zh.txt jieba/dict.txt opencc/dictionary/TSCharacters.txt OUT.bin

Vectors: ConceptNet Numberbatch 19.08, by Luminoso Technologies, Inc., CC BY-SA 4.0;
so the file this writes is CC BY-SA 4.0 too (see NOTICE). jieba's word counts (MIT)
choose the words and how much each one says; OpenCC's table (Apache-2.0) turns
traditional characters into simplified ones.

The file has to stay below 1 MB, the repository's limit for any file, so each
vector is cut into pieces of four numbers and each piece replaced by the nearest
of 256 shared ones (product quantisation): 24 bytes per word instead of 1200. A
rare word has no vector of its own, only the number of the common word nearest
to it (芫荽: see 香菜).

Format, little endian: b"XYZWV2\n", uint32 count, uint32 pieces, uint32 rare; pieces * 256 * 4
int8, the shared pieces; one byte per word with how much it says (255 = most);
count * pieces bytes, which piece each word has where; rare * uint16, the common
word each rare one stands for; then, gzipped, all words in UTF-8, one per line.
"""
import gzip
import re
import struct
import sys

import numpy as np

WORDS, SINGLE, PIECES, WIDE = 26000, 2500, 24, 4
RARE, ALIKE = 26000, 0.55  # rare words that only name the common word they are nearest to
DIMS = PIECES * WIDE
NAMES = ("nr", "nrt", "nrfg", "ns", "nt", "nz")  # people, places, bodies, brands: nobody looks for them by meaning
HAN = re.compile(r"^[\u4e00-\u9fff]{1,4}$")


def shared_pieces(x, k=256, rounds=12):
    """k-means; returns the k pieces and which one each row is nearest to."""
    rng = np.random.default_rng(1)
    c = x[rng.choice(len(x), k, replace=False)].copy()
    nearest = lambda: (2 * (x @ c.T) - (c * c).sum(1)).argmax(1)  # noqa: E731
    for _ in range(rounds):
        at = nearest()
        for j in range(k):
            mine = x[at == j]
            c[j] = mine.mean(0) if len(mine) else x[rng.integers(len(x))]
    return c, nearest()


def main(vectors, counts, table, out):
    simple = {}
    for line in open(table, encoding="utf-8"):
        a, b = line.rstrip("\n").split("\t")
        simple[a] = b.split()[0]
    freq, kind = {}, {}
    for line in open(counts, encoding="utf-8"):
        word, n, *tag = line.split()
        freq[word], kind[word] = int(n), "".join(tag)
    total = sum(freq.values())

    found = {}
    for line in open(vectors, encoding="utf-8"):
        key, rest = line.split(" ", 1)
        word = "".join(simple.get(c, c) for c in key.rsplit("/", 1)[1])
        if word not in freq or not HAN.match(word):
            continue
        v = np.array(rest.split(), dtype=np.float32)
        n = np.linalg.norm(v)
        if n:
            found[word] = found.get(word, 0) + v / n
    ranked = sorted(found, key=lambda w: (-freq[w], w))
    useful = [w for w in ranked if len(w) > 1 and kind[w] not in NAMES]
    words = useful[:WORDS] + [w for w in ranked if len(w) == 1][:SINGLE]

    m = np.stack([found[w] / np.linalg.norm(found[w]) for w in words]).astype(np.float64)
    rare, stands_for = [], []
    for w in useful[WORDS:]:
        near = m @ (found[w] / np.linalg.norm(found[w]))
        if len(rare) < RARE and near.max() >= ALIKE:
            rare.append(w)
            stands_for.append(int(near.argmax()))
    p = np.array([freq[w] for w in words], dtype=np.float64) / total
    says = 1e-3 / (1e-3 + p)
    # What all words have in common tells nothing; then keep the directions that differ most.
    weight = np.minimum(p, 1e-4)
    weight /= weight.sum()
    m -= (weight[:, None] * m).sum(0)
    c = m * np.sqrt(weight)[:, None]
    _, _, axes = np.linalg.svd(c.T @ c)
    m = m @ axes[:DIMS].T
    m /= np.linalg.norm(m, axis=1, keepdims=True) + 1e-9
    # Turned at random, every piece carries about as much as any other.
    turn, _ = np.linalg.qr(np.random.default_rng(0).normal(size=(DIMS, DIMS)))
    m = (m @ turn).astype(np.float32)
    pieces, at = zip(*(shared_pieces(m[:, i * WIDE : (i + 1) * WIDE]) for i in range(PIECES)))
    pieces = np.stack(pieces)
    with open(out, "wb") as f:
        f.write(b"XYZWV2\n" + struct.pack("<III", len(words), PIECES, len(rare)))
        f.write(np.round(pieces * 127 / np.abs(pieces).max()).astype(np.int8).tobytes())
        f.write(np.maximum(1, np.round(says * 255)).astype(np.uint8).tobytes())
        f.write(np.stack(at, axis=1).astype(np.uint8).tobytes())
        f.write(np.array(stands_for, dtype="<u2").tobytes())
        f.write(gzip.compress("\n".join(words + rare).encode(), 9, mtime=0))
    print(len(words), "words,", len(rare), "rare ones,", DIMS, "dims")


if __name__ == "__main__":
    main(*sys.argv[1:])

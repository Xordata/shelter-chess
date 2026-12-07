#!/usr/bin/env python3
"""Читатель сегментов SSG1 (stdlib-only) — кросс-языковая проверка формата.

Использование: python training/read_segment.py <файл.ssg1> [--dump-first]
Выводит заголовок, метаданные, сводку по играм; с --dump-first — разбор
первой позиции (ход, битые плоскости, policy-цель).
"""
import json
import struct
import sys
import zlib
from pathlib import Path


def read_segment(data):
    assert len(data) >= 24 and data[:4] == b"SSG1", "не SSG1"
    assert struct.unpack_from("<I", data, 4)[0] == 1, "версия не 1"
    if zlib.crc32(data[:-4]) != struct.unpack_from("<I", data, len(data) - 4)[0]:
        raise ValueError("CRC не совпал")
    planes, ng, mlen = struct.unpack_from("<3I", data, 8)
    meta = data[20 : 20 + mlen]
    p = 20 + mlen
    games = []
    for _ in range(ng):
        result = data[p]
        p += 1
        (npos,) = struct.unpack_from("<I", data, p)
        p += 4
        positions = []
        for _ in range(npos):
            bits = struct.unpack_from(f"<{planes}Q", data, p)
            p += 8 * planes
            (nn,) = struct.unpack_from("<H", data, p)
            p += 2
            policy = []
            for _ in range(nn):
                idx, prob = struct.unpack_from("<Hf", data, p)
                p += 6
                policy.append((idx, prob))
            value, move = struct.unpack_from("<fH", data, p)
            p += 6
            positions.append((bits, policy, value, move))
        games.append((result, positions))
    assert p == len(data) - 4, "хвост мусора"
    return planes, meta, games


def main():
    path = Path(sys.argv[1])
    planes, meta, games = read_segment(path.read_bytes())
    print(f"файл: {path.name} | плоскостей: {planes} | игр: {len(games)}")
    print(f"meta: {meta.decode() if meta else '(нет)'}")
    for i, (res, positions) in enumerate(games):
        print(f"  игра {i}: result={res} позиций={len(positions)}")
    if "--dump-first" in sys.argv and games and games[0][1]:
        bits, policy, value, move = games[0][1][0]
        stm = "чёрные" if (bits[12] & 1) else "белые"
        print(f"первая позиция: ход {stm}, value={value:.2f}, "
              f"move={move >> 6}{move % 64}, policy top-5:")
        for idx, prob in sorted(policy, key=lambda e: -e[1])[:5]:
            print(f"  {idx >> 6}->{idx % 64}: {prob:.3f}")
    total = sum(len(g[1]) for g in games)
    print(f"итого позиций: {total}")


if __name__ == "__main__":
    main()

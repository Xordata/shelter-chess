#!/usr/bin/env python3
"""Независимый float64-референс прямого прохода SCH1.

Читает testdata/net_small.sch1 + testdata/input.bin, пишет testdata/expected.json
{value, policy}. Совпадение Go-интерпретатора с этим — верификация формата и графа.
Только stdlib (struct, json) — numpy не нужен для фикстуры 17x8x2.
"""
import json
import math
import struct
import sys
from pathlib import Path

TD = Path(sys.argv[1]) if len(sys.argv) > 1 else Path("internal/netint8/testdata")


def parse_sch1(data):
    assert data[:4] == b"SCH1" and struct.unpack_from("<I", data, 4)[0] == 1
    planes, channels, blocks, headch, nl = struct.unpack_from("<5I", data, 8)
    assert nl == 1 + 2 * blocks + 5
    p = 28
    layers = []
    for _ in range(nl):
        kind = data[p]
        p += 1
        in_, out = struct.unpack_from("<2I", data, p)
        p += 8
        (ws,) = struct.unpack_from("<f", data, p)
        p += 4
        bias = list(struct.unpack_from(f"<{out}f", data, p))
        p += 4 * out
        nw = in_ * out * (9 if kind == 1 else 1)
        w = list(struct.unpack_from(f"<{nw}b", data, p))
        p += nw
        layers.append((kind, in_, out, ws, bias, w))
    assert p == len(data)
    return planes, channels, blocks, headch, layers


def conv3(x, layer, relu_out):
    kind, in_, out, ws, bias, w = layer
    y = [[0.0] * 64 for _ in range(out)]
    for i in range(in_):
        xi = x[i]
        for pos in range(64):
            xv = xi[pos]
            if xv == 0.0:
                continue
            r, c = divmod(pos, 8)
            for o in range(out):
                wb = (o * in_ + i) * 9
                yo = y[o]
                for kr in range(3):
                    rr = r - kr + 1  # кросс-корреляция, как nn.Conv2d
                    if not 0 <= rr <= 7:
                        continue
                    for kc in range(3):
                        cc = c - kc + 1
                        if not 0 <= cc <= 7:
                            continue
                        yo[rr * 8 + cc] += xv * w[wb + kr * 3 + kc]
    for o in range(out):
        b, yo = bias[o], y[o]
        for pos in range(64):
            v = yo[pos] * ws + b
            yo[pos] = max(0.0, v) if relu_out else v
    return y


def fc(x, layer, relu_out):
    kind, in_, out, ws, bias, w = layer
    y = []
    for o in range(out):
        acc = 0.0
        wb = o * in_
        for i in range(in_):
            acc += x[i] * w[wb + i]
        v = acc * ws + bias[o]
        y.append(max(0.0, v) if relu_out else v)
    return y


def gap(x):
    return [sum(ch) / 64.0 for ch in x]


def main():
    planes, channels, blocks, headch, layers = parse_sch1((TD / "net_small.sch1").read_bytes())
    raw = (TD / "input.bin").read_bytes()
    flat = struct.unpack(f"<{len(raw) // 4}f", raw)
    x = [list(flat[i * 64:(i + 1) * 64]) for i in range(planes)]
    li = 0
    x = conv3(x, layers[li], True)
    li += 1
    for _ in range(blocks):
        prev = x
        a = conv3(x, layers[li], True)
        li += 1
        c = conv3(a, layers[li], False)
        li += 1
        x = [max(0.0, c[ch][p] + prev[ch][p]) for ch in range(len(x)) for p in range(64)]
        x = [x[ch * 64:(ch + 1) * 64] for ch in range(len(x) // 64)]
    ph = gap(conv3(x, layers[li], True))
    li += 1
    policy = fc(ph, layers[li], False)
    li += 1
    vh = gap(conv3(x, layers[li], True))
    li += 1
    vh = fc(vh, layers[li], True)
    li += 1
    vh = fc(vh, layers[li], False)
    out = {"value": math.tanh(vh[0]), "policy": policy}
    (TD / "expected.json").write_text(json.dumps(out))
    print(f"value={out['value']:.6f} policy[0..3]={policy[:4]}")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Независимый float64-референс прямого прохода SCH1 (v1 и v2/attn).

Читает testdata/net_small.sch1 (+ net_attn.sch1, если есть) + testdata/input.bin,
пишет testdata/expected.json (и expected_attn.json) {value, policy}.
Совпадение Go-интерпретатора с этим — верификация формата и графа.
Только stdlib (struct, json).
"""
import json
import math
import struct
import sys
from pathlib import Path

TD = Path(sys.argv[1]) if len(sys.argv) > 1 else Path("internal/netint8/testdata")

KIND_CONV3, KIND_FC, KIND_ATTN = 1, 2, 3


def parse_sch1(data):
    assert data[:4] == b"SCH1"
    (ver,) = struct.unpack_from("<I", data, 4)
    assert ver in (1, 2)
    planes, channels, blocks, headch, nl = struct.unpack_from("<5I", data, 8)
    assert nl == 1 + 2 * blocks + (6 if ver == 2 else 5)
    p = 28
    layers = []
    for _ in range(nl):
        kind = data[p]
        p += 1
        in_, out = struct.unpack_from("<2I", data, p)
        p += 8
        if kind == KIND_ATTN:
            (heads,) = struct.unpack_from("<B", data, p)
            p += 1
            qkv_s, o_s, pos_s = struct.unpack_from("<3f", data, p)
            p += 12
            gamma = list(struct.unpack_from(f"<{in_}f", data, p))
            p += 4 * in_
            beta = list(struct.unpack_from(f"<{in_}f", data, p))
            p += 4 * in_
            wqkv = list(struct.unpack_from(f"<{3 * in_ * out}b", data, p))
            p += 3 * in_ * out
            wo = list(struct.unpack_from(f"<{in_ * out}b", data, p))
            p += in_ * out
            wpos = list(struct.unpack_from(f"<{64 * in_}b", data, p))
            p += 64 * in_
            layers.append((kind, in_, out, qkv_s, o_s, pos_s, heads,
                           gamma, beta, wqkv, wo, wpos))
            continue
        (ws,) = struct.unpack_from("<f", data, p)
        p += 4
        bias = list(struct.unpack_from(f"<{out}f", data, p))
        p += 4 * out
        nw = in_ * out * (9 if kind == KIND_CONV3 else 1)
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


def attn(x, layer):
    """v2: y = x + Wo·MHA(LN(x)+pos). x — [C][64] channel-major."""
    (_, C, _, qkv_s, o_s, pos_s, heads, gamma, beta, wqkv, wo, wpos) = layer
    d = C // heads
    eps = 1e-5
    h = []  # token-major [64][C]
    for s in range(64):
        col = [x[c][s] for c in range(C)]
        mean = sum(col) / C
        var = sum((v - mean) ** 2 for v in col) / C
        inv = 1.0 / math.sqrt(var + eps)
        h.append([gamma[c] * ((col[c] - mean) * inv) + beta[c] + wpos[s * C + c] * pos_s
                  for c in range(C)])
    qkv = []
    for s in range(64):
        hs = h[s]
        qkv.append([qkv_s * sum(hs[c] * wqkv[o * C + c] for c in range(C))
                    for o in range(3 * C)])
    qs = 1.0 / math.sqrt(d)
    ctx = [[0.0] * C for _ in range(64)]
    for hd in range(heads):
        off = hd * d
        for i in range(64):
            qi = qkv[i][off:off + d]
            sc = [sum(qi[t] * qkv[j][C + off + t] for t in range(d)) * qs
                  for j in range(64)]
            mx = max(sc)
            ex = [math.exp(v - mx) for v in sc]
            tot = sum(ex)
            pr = [v / tot for v in ex]
            for t in range(d):
                ctx[i][off + t] = sum(pr[j] * qkv[j][2 * C + off + t] for j in range(64))
    y = [x[c][:] for c in range(C)]
    for s in range(64):
        cs = ctx[s]
        for o in range(C):
            y[o][s] += o_s * sum(cs[c] * wo[o * C + c] for c in range(C))
    return y


def gap(x):
    return [sum(ch) / 64.0 for ch in x]


def forward(planes, channels, blocks, headch, layers, x):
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
    if layers[li][0] == KIND_ATTN:
        x = attn(x, layers[li])
        li += 1
    ph = gap(conv3(x, layers[li], True))
    li += 1
    policy = fc(ph, layers[li], False)
    li += 1
    vh = gap(conv3(x, layers[li], True))
    li += 1
    vh = fc(vh, layers[li], True)
    li += 1
    vh = fc(vh, layers[li], False)
    return policy, math.tanh(vh[0])


def run(net_file, out_file):
    planes, channels, blocks, headch, layers = parse_sch1((TD / net_file).read_bytes())
    raw = (TD / "input.bin").read_bytes()
    flat = struct.unpack(f"<{len(raw) // 4}f", raw)
    x = [list(flat[i * 64:(i + 1) * 64]) for i in range(planes)]
    policy, value = forward(planes, channels, blocks, headch, layers, x)
    out = {"value": value, "policy": policy}
    (TD / out_file).write_text(json.dumps(out))
    print(f"{net_file}: value={value:.6f} policy[0..3]={policy[:4]}")


def main():
    run("net_small.sch1", "expected.json")
    if (TD / "net_attn.sch1").exists():
        run("net_attn.sch1", "expected_attn.json")


if __name__ == "__main__":
    main()

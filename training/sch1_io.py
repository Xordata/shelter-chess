"""SCH1: импорт/экспорт весов (Python-сторона, stdlib + torch).

Числа совпадают с internal/netint8 (байтовый layout — docs/architecture.md).
"""
import struct

import torch

KIND_CONV3, KIND_FC = 1, 2


def parse_sch1(data):
    """bytes → (planes, channels, blocks, headch, layers); layer = dict."""
    assert data[:4] == b"SCH1" and struct.unpack_from("<I", data, 4)[0] == 1, "не SCH1"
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
        bias = torch.tensor(struct.unpack_from(f"<{out}f", data, p), dtype=torch.float32)
        p += 4 * out
        nw = in_ * out * (9 if kind == KIND_CONV3 else 1)
        w = torch.tensor(struct.unpack_from(f"<{nw}b", data, p), dtype=torch.float32)
        p += nw
        layers.append({"kind": kind, "in": in_, "out": out, "ws": ws, "bias": bias, "w": w})
    assert p == len(data)
    return planes, channels, blocks, headch, layers


def quantize(t):
    """Per-tensor симметричный int8: (int8-веса, scale)."""
    scale = max(t.abs().max().item() / 127.0, 1e-8)
    q = torch.round(t / scale).clamp(-127, 127).to(torch.int8)
    return q, scale


def export_sch1(planes, channels, blocks, headch, layers):
    """layers (как в parse_sch1, но w/bias — float torch) → bytes SCH1."""
    out = bytearray(b"SCH1" + struct.pack("<I", 1))
    out += struct.pack("<5I", planes, channels, blocks, headch, len(layers))
    for L in layers:
        q, ws = quantize(L["w"])
        out += bytes([L["kind"]]) + struct.pack("<2I", L["in"], L["out"]) + struct.pack("<f", ws)
        out += struct.pack(f"<{L['out']}f", *L["bias"].tolist())
        out += q.numpy().tobytes()
    return bytes(out)

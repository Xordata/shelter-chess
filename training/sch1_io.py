"""SCH1: импорт/экспорт весов (Python-сторона, stdlib + torch).

Числа совпадают с internal/netint8 (байтовый layout — docs/architecture.md).
"""
import struct

import torch

KIND_CONV3, KIND_FC, KIND_ATTN = 1, 2, 3


def parse_sch1(data):
    """bytes → (planes, channels, blocks, headch, layers, version); layer = dict.

    v2: слои содержат ровно один attn (после ствола):
    {"kind": 3, "in": C, "out": C, "heads", "ws", "os", "ps",
     "gamma", "beta", "wqkv", "wo", "wpos"} — w* в сыром int8 (как float),
    масштабы отдельно (девантитизация у потребителя).
    """
    assert data[:4] == b"SCH1", "не SCH1"
    (version,) = struct.unpack_from("<I", data, 4)
    assert version in (1, 2), "не SCH1"
    planes, channels, blocks, headch, nl = struct.unpack_from("<5I", data, 8)
    assert nl == 1 + 2 * blocks + (6 if version == 2 else 5)
    p = 28
    layers = []
    for _ in range(nl):
        kind = data[p]
        p += 1
        in_, out = struct.unpack_from("<2I", data, p)
        p += 8
        assert kind != KIND_ATTN or version == 2, "attn только в v2"
        if kind == KIND_ATTN:
            (heads,) = struct.unpack_from("<B", data, p)
            p += 1
            ws, os_, ps = struct.unpack_from("<3f", data, p)
            p += 12
            gamma = torch.tensor(struct.unpack_from(f"<{in_}f", data, p), dtype=torch.float32)
            p += 4 * in_
            beta = torch.tensor(struct.unpack_from(f"<{in_}f", data, p), dtype=torch.float32)
            p += 4 * in_
            wqkv = torch.tensor(struct.unpack_from(f"<{3 * in_ * out}b", data, p),
                                dtype=torch.float32)
            p += 3 * in_ * out
            wo = torch.tensor(struct.unpack_from(f"<{in_ * out}b", data, p),
                              dtype=torch.float32)
            p += in_ * out
            wpos = torch.tensor(struct.unpack_from(f"<{64 * in_}b", data, p),
                                dtype=torch.float32)
            p += 64 * in_
            layers.append({"kind": kind, "in": in_, "out": out, "heads": heads,
                           "ws": ws, "os": os_, "ps": ps, "gamma": gamma,
                           "beta": beta, "wqkv": wqkv, "wo": wo, "wpos": wpos})
            continue
        (ws,) = struct.unpack_from("<f", data, p)
        p += 4
        bias = torch.tensor(struct.unpack_from(f"<{out}f", data, p), dtype=torch.float32)
        p += 4 * out
        nw = in_ * out * (9 if kind == KIND_CONV3 else 1)
        w = torch.tensor(struct.unpack_from(f"<{nw}b", data, p), dtype=torch.float32)
        p += nw
        layers.append({"kind": kind, "in": in_, "out": out, "ws": ws, "bias": bias, "w": w})
    assert p == len(data)
    return planes, channels, blocks, headch, layers, version


def quantize(t):
    """Per-tensor симметричный int8: (int8-веса, scale)."""
    scale = max(t.abs().max().item() / 127.0, 1e-8)
    q = torch.round(t / scale).clamp(-127, 127).to(torch.int8)
    return q, scale


def export_sch1(planes, channels, blocks, headch, layers):
    """layers (как в parse_sch1, но w/bias — float torch) → bytes SCH1.

    Attn-слой: ключи heads/ws/os/ps не нужны — масштабы считаются quantize()
    по каждой из трёх групп весов; gamma/beta пишутся как есть (не квантуются).
    Версия 2 ставится автоматически при наличии attn-слоя.
    """
    version = 2 if any(L["kind"] == KIND_ATTN for L in layers) else 1
    out = bytearray(b"SCH1" + struct.pack("<I", version))
    out += struct.pack("<5I", planes, channels, blocks, headch, len(layers))
    for L in layers:
        if L["kind"] == KIND_ATTN:
            qk, ws = quantize(L["wqkv"])
            qo, os_ = quantize(L["wo"])
            qp, ps = quantize(L["wpos"])
            c = L["in"]
            out += bytes([KIND_ATTN]) + struct.pack("<2I", c, c)
            out += bytes([L["heads"]]) + struct.pack("<3f", ws, os_, ps)
            out += struct.pack(f"<{c}f", *L["gamma"].tolist())
            out += struct.pack(f"<{c}f", *L["beta"].tolist())
            out += qk.numpy().tobytes() + qo.numpy().tobytes() + qp.numpy().tobytes()
            continue
        q, ws = quantize(L["w"])
        out += bytes([L["kind"]]) + struct.pack("<2I", L["in"], L["out"]) + struct.pack("<f", ws)
        out += struct.pack(f"<{L['out']}f", *L["bias"].tolist())
        out += q.numpy().tobytes()
    return bytes(out)

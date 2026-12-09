"""Модель PyTorch, точно повторяющая граф SCH1 (см. docs/architecture.md).

Совпадение с Go-интерпретатором — контракт, проверяется test_parity.py.
Layout весов nn.Conv2d [out,in,kh,kw] в C-порядке = SCH1 (o*In+i)*9+kr*3+kc —
пересылка весов прямая, без перестановок.

v2: AttnBlock (pre-LN MHSA с остатком) после residual-ствола. Веса внимания
проходят через fake-quant (per-tensor симметричный int8, та же формула, что
sch1_io.quantize) прямо в forward — QAT с первого шага; экспорт таких весов
потеря не несёт (roundtrip точный).
"""
import math

import torch
import torch.nn as nn
import torch.nn.functional as F

from sch1_io import KIND_CONV3, KIND_FC, KIND_ATTN, parse_sch1


def fake_quant(t):
    """Per-tensor симметричный int8 fake-quant (копия sch1_io.quantize в dequant)."""
    scale = torch.clamp(t.abs().amax() / 127.0, min=1e-8)
    return torch.round(t / scale).clamp(-127, 127) * scale


class AttnBlock(nn.Module):
    """y = x + Wo·MHA(LN(x)+pos); x [B,C,64]; QAT-only (fake-quant внутри)."""

    def __init__(self, channels, heads):
        super().__init__()
        assert channels % heads == 0
        self.C, self.H = channels, heads
        self.ln = nn.LayerNorm(channels)
        self.wqkv = nn.Parameter(torch.zeros(3 * channels, channels))
        self.wo = nn.Parameter(torch.zeros(channels, channels))
        self.pos = nn.Parameter(torch.zeros(64, channels))
        nn.init.normal_(self.wqkv, std=0.02)
        nn.init.normal_(self.wo, std=0.02)

    def forward(self, x):
        B = x.shape[0]
        t = x.transpose(1, 2)  # [B,64,C] — токены-клетки
        h = self.ln(t) + fake_quant(self.pos)
        qkv = h @ fake_quant(self.wqkv).t()  # [B,64,3C]
        d = self.C // self.H
        q = qkv[..., : self.C].view(B, 64, self.H, d).transpose(1, 2)
        k = qkv[..., self.C:2 * self.C].view(B, 64, self.H, d).transpose(1, 2)
        v = qkv[..., 2 * self.C:].view(B, 64, self.H, d).transpose(1, 2)
        a = torch.softmax(q @ k.transpose(-1, -2) / math.sqrt(d), dim=-1)
        ctx = (a @ v).transpose(1, 2).reshape(B, 64, self.C)
        return (t + ctx @ fake_quant(self.wo).t()).transpose(1, 2)


class Net(nn.Module):
    def __init__(self, planes, channels, blocks, headch, heads=0):
        super().__init__()
        self.geo = (planes, channels, blocks, headch)
        self.heads = heads
        self.c0 = nn.Conv2d(planes, channels, 3, padding=1)
        self.res = nn.ModuleList([
            nn.ModuleList([nn.Conv2d(channels, channels, 3, padding=1),
                           nn.Conv2d(channels, channels, 3, padding=1)])
            for _ in range(blocks)])
        self.attn = AttnBlock(channels, heads) if heads else None
        self.pconv = nn.Conv2d(channels, headch, 3, padding=1)
        self.pfc = nn.Linear(headch, 4096)
        self.vconv = nn.Conv2d(channels, headch, 3, padding=1)
        self.vfc1 = nn.Linear(headch, 64)
        self.vfc2 = nn.Linear(64, 1)

    def forward(self, x):
        """x: [B, planes, 8, 8] → (policy [B,4096], value [B])."""
        h = F.relu(self.c0(x))
        for a, b in self.res:
            h = F.relu(h + b(F.relu(a(h))))
        if self.attn is not None:
            h = self.attn(h.flatten(2)).view_as(h)
        p = F.relu(self.pconv(h)).flatten(2).mean(2)
        policy = self.pfc(p)
        v = F.relu(self.vconv(h)).flatten(2).mean(2)
        value = torch.tanh(self.vfc2(F.relu(self.vfc1(v)))).squeeze(-1)
        return policy, value

    def to_sch1_layers(self):
        """модуль → список layers для export_sch1 (float-веса)."""
        planes, ch, blocks, hc = self.geo
        L = []

        def conv(m):
            return {"kind": KIND_CONV3, "in": m.in_channels, "out": m.out_channels,
                    "w": m.weight.detach().flatten(), "bias": m.bias.detach()}

        def fc(m):
            return {"kind": KIND_FC, "in": m.in_features, "out": m.out_features,
                    "w": m.weight.detach().flatten(), "bias": m.bias.detach()}

        L.append(conv(self.c0))
        for a, b in self.res:
            L.append(conv(a))
            L.append(conv(b))
        if self.attn is not None:
            a = self.attn
            L.append({"kind": KIND_ATTN, "in": a.C, "out": a.C, "heads": a.H,
                      "wqkv": a.wqkv.detach(), "wo": a.wo.detach(),
                      "wpos": a.pos.detach(), "gamma": a.ln.weight.detach(),
                      "beta": a.ln.bias.detach()})
        L += [conv(self.pconv), fc(self.pfc), conv(self.vconv), fc(self.vfc1), fc(self.vfc2)]
        return L


def load_sch1(path):
    """SCH1-файл (v1 или v2) → (Net с диквантованными весами, геометрия)."""
    data = open(path, "rb").read()
    planes, ch, blocks, hc, layers, _ver = parse_sch1(data)
    aL = next((L for L in layers if L["kind"] == KIND_ATTN), None)
    heads = aL["heads"] if aL else 0
    net = Net(planes, ch, blocks, hc, heads)
    plain = [L for L in layers if L["kind"] != KIND_ATTN]
    mods = [net.c0] + [m for pair in net.res for m in pair] + \
           [net.pconv, net.pfc, net.vconv, net.vfc1, net.vfc2]
    with torch.no_grad():
        for m, L in zip(mods, plain):
            kind = KIND_CONV3 if isinstance(m, nn.Conv2d) else KIND_FC
            assert m.weight.numel() == L["w"].numel() and L["kind"] == kind, "граф не совпал"
            scale = L["ws"]
            if kind == KIND_CONV3:
                m.weight.copy_(L["w"].reshape(m.weight.shape) * scale)
            else:
                m.weight.copy_(L["w"].reshape(m.weight.shape) * scale)
            m.bias.copy_(L["bias"])
        if aL is not None:
            assert net.attn is not None
            a = net.attn
            a.wqkv.copy_(aL["wqkv"].reshape(3 * ch, ch) * aL["ws"])
            a.wo.copy_(aL["wo"].reshape(ch, ch) * aL["os"])
            a.pos.copy_(aL["wpos"].reshape(64, ch) * aL["ps"])
            a.ln.weight.copy_(aL["gamma"])
            a.ln.bias.copy_(aL["beta"])
    return net, (planes, ch, blocks, hc)

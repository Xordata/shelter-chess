"""Модель PyTorch, точно повторяющая граф SCH1 (см. docs/architecture.md).

Совпадение с Go-интерпретатором — контракт, проверяется test_parity.py.
Layout весов nn.Conv2d [out,in,kh,kw] в C-порядке = SCH1 (o*In+i)*9+kr*3+kc —
пересылка весов прямая, без перестановок.
"""
import torch
import torch.nn as nn
import torch.nn.functional as F

from sch1_io import KIND_CONV3, KIND_FC, parse_sch1


class Net(nn.Module):
    def __init__(self, planes, channels, blocks, headch):
        super().__init__()
        self.geo = (planes, channels, blocks, headch)
        self.c0 = nn.Conv2d(planes, channels, 3, padding=1)
        self.res = nn.ModuleList([
            nn.ModuleList([nn.Conv2d(channels, channels, 3, padding=1),
                           nn.Conv2d(channels, channels, 3, padding=1)])
            for _ in range(blocks)])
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
        L += [conv(self.pconv), fc(self.pfc), conv(self.vconv), fc(self.vfc1), fc(self.vfc2)]
        return L


def load_sch1(path):
    """SCH1-файл → (Net с диквантованными весами, геометрия)."""
    data = open(path, "rb").read()
    planes, ch, blocks, hc, layers = parse_sch1(data)
    net = Net(planes, ch, blocks, hc)
    mods = [net.c0] + [m for pair in net.res for m in pair] + \
           [net.pconv, net.pfc, net.vconv, net.vfc1, net.vfc2]
    with torch.no_grad():
        for m, L in zip(mods, layers):
            kind = KIND_CONV3 if isinstance(m, nn.Conv2d) else KIND_FC
            assert m.weight.numel() == L["w"].numel() and L["kind"] == kind, "граф не совпал"
            scale = L["ws"]
            if kind == KIND_CONV3:
                m.weight.copy_(L["w"].reshape(m.weight.shape) * scale)
            else:
                m.weight.copy_(L["w"].reshape(m.weight.shape) * scale)
            m.bias.copy_(L["bias"])
    return net, (planes, ch, blocks, hc)

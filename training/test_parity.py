"""Контрактный тест: PyTorch-модель на весах SCH1 == Go-интерпретатор (expected.json).

Тот же фикстурный треугольник, что и ref_forward.py: Go↔Python↔PyTorch.
v2/attn: парити по тому же допуску, но экспорт-roundtrip ЖЁСТЧЕ (1e-5):
веса внимания QAT лежат на int8-сетке (fake_quant в forward), поэтому повторный
экспорт attention-сети обязан быть почти точным — размытие допуска = PTQ просочился.
Запуск из корня репозитория: python training/test_parity.py
"""
import json
import struct
from pathlib import Path

import torch

from model import load_sch1
from sch1_io import export_sch1, parse_sch1

TD = Path("internal/netint8/testdata")
TOL = 1e-4


def load_input(planes):
    raw = (TD / "input.bin").read_bytes()
    flat = struct.unpack(f"<{len(raw) // 4}f", raw)
    return torch.tensor(flat, dtype=torch.float32).reshape(planes, 8, 8).unsqueeze(0)


def load_sch1_from_bytes(data):
    import tempfile
    with tempfile.NamedTemporaryFile(suffix=".sch1", delete=False) as f:
        f.write(data)
        path = f.name
    try:
        return load_sch1(path)
    finally:
        Path(path).unlink()


def check(net_file, exp_file, rt_tol):
    planes, ch, blocks, hc, _layers, ver = parse_sch1((TD / net_file).read_bytes())
    net, geo = load_sch1(str(TD / net_file))
    assert geo == (planes, ch, blocks, hc)
    x = load_input(planes)
    with torch.no_grad():
        pol, val = net(x)
    exp = json.loads((TD / exp_file).read_text())
    dv = abs(val.item() - exp["value"])
    dp = max(abs(a - b) / max(1.0, abs(b)) for a, b in zip(pol[0].tolist(), exp["policy"]))
    print(f"{net_file} (v{ver}): value diff={dv:.2e} policy max rel diff={dp:.2e}")
    assert dv < TOL and dp < TOL, f"PyTorch разошёлся с Go-интерпретатором ({net_file})"
    # экспорт уже int8-весов обратно должен быть стабильным (девантитизация)
    data2 = export_sch1(planes, ch, blocks, hc, net.to_sch1_layers())
    net2, _ = load_sch1_from_bytes(data2)
    with torch.no_grad():
        pol2, _ = net2(x)
    d2 = max(abs(a - b) for a, b in zip(pol[0].tolist(), pol2[0].tolist()))
    print(f"{net_file}: export roundtrip policy max abs diff={d2:.2e}")
    assert d2 < rt_tol, f"экспорт SCH1 исказил сеть ({net_file})"


def main():
    check("net_small.sch1", "expected.json", 1e-3)
    if (TD / "net_attn.sch1").exists():
        check("net_attn.sch1", "expected_attn.json", 1e-5)
    print("PARITY OK")


if __name__ == "__main__":
    main()

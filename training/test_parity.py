"""Контрактный тест: PyTorch-модель на весах SCH1 == Go-интерпретатор (expected.json).

Тот же фикстурный треугольник, что и ref_forward.py: Go↔Python↔PyTorch.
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


def main():
    planes, ch, blocks, hc, _ = parse_sch1((TD / "net_small.sch1").read_bytes())
    net, geo = load_sch1(str(TD / "net_small.sch1"))
    assert geo == (planes, ch, blocks, hc)
    raw = (TD / "input.bin").read_bytes()
    flat = struct.unpack(f"<{len(raw) // 4}f", raw)
    x = torch.tensor(flat, dtype=torch.float32).reshape(planes, 8, 8).unsqueeze(0)
    with torch.no_grad():
        pol, val = net(x)
    exp = json.loads((TD / "expected.json").read_text())
    dv = abs(val.item() - exp["value"])
    dp = max(abs(a - b) / max(1.0, abs(b)) for a, b in zip(pol[0].tolist(), exp["policy"]))
    print(f"parity: value diff={dv:.2e} policy max rel diff={dp:.2e}")
    assert dv < TOL and dp < TOL, "PyTorch разошёлся с Go-интерпретатором"
    # экспорт уже int8-весов обратно должен быть стабильным (девантитизация)
    data2 = export_sch1(planes, ch, blocks, hc, net.to_sch1_layers())
    net2, _ = load_sch1_from_bytes(data2)
    with torch.no_grad():
        pol2, val2 = net2(x)
    d2 = max(abs(a - b) for a, b in zip(pol[0].tolist(), pol2[0].tolist()))
    print(f"export roundtrip: policy max abs diff={d2:.2e}")
    assert d2 < 1e-3, "экспорт SCH1 исказил сеть"
    print("PARITY OK")


def load_sch1_from_bytes(data):
    import tempfile
    with tempfile.NamedTemporaryFile(suffix=".sch1", delete=False) as f:
        f.write(data)
        path = f.name
    try:
        return load_sch1(path)
    finally:
        Path(path).unlink()


if __name__ == "__main__":
    main()

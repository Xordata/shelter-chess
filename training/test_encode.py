"""Сверка Python-энкодера плоскостей с Go (cmd/planedump). Запуск из корня репо."""
import struct
import subprocess
import sys

import chess

sys.path.insert(0, "training")
from encode import planes_bits  # noqa: E402

FENS = [
    "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
    "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
    "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
    "r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5Q2/PPPP1PPP/RNB1K1NR b KQkq - 3 4",
    "4k3/8/8/8/8/8/8/4K2R w K - 0 1",
    "4k3/8/8/8/8/8/8/R3K3 w Q - 0 1",
    "4k3/8/8/8/8/8/8/4K3 w - - 0 1",
]


def main():
    bad = 0
    for fen in FENS:
        b = chess.Board(fen)
        py = struct.pack("<17Q", *planes_bits(b)).hex()
        go = subprocess.run(
            ["go", "run", "./cmd/planedump", fen],
            capture_output=True, text=True, check=True).stdout.strip()
        mark = "OK " if py == go else "FAIL"
        if py != go:
            bad += 1
            print(f"{mark} {fen}\n  py={py}\n  go={go}")
        else:
            print(f"{mark} {fen}")
    if bad:
        sys.exit(1)
    print("ENCODE PARITY OK")


if __name__ == "__main__":
    main()

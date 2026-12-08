"""Переанализ партий Stockfish'ом: метки на позициях СВОЕЙ игры (one-hot + дистанция мата).

Вход — файл cmd/match -pgn формата: "<fen> | <uci-ходы через пробел> | <результат>".
Позиции берются из распределения собственного поиска движка — то, чего не даёт
разметка корневых позиций.

Пример:
  python reanalyze.py --pgn sp.pgn --sf stockfish --out sp_r1.ssg1 --sample-every 2
"""
import argparse
import math

import chess
import chess.engine

from encode import move_idx, planes_bits, write_segment


def label_position(engine, bd, depth, wall):
    infos = engine.analyse(bd, chess.engine.Limit(depth=depth, time=wall), multipv=1)
    info = infos[0]
    pv = info.get("pv")
    if not pv:
        return None
    sc = info["score"].pov(bd.turn)
    if sc.is_mate():
        d = abs(sc.mate())
        value = math.copysign(1.0 - min(d, 60) / 100.0, sc.mate())
    else:
        value = math.tanh(sc.score() / 300.0)
    idx = move_idx(pv[0])
    return (planes_bits(bd), [(idx, 1.0)], value, idx)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--pgn", required=True)
    ap.add_argument("--sf", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--sample-every", type=int, default=2)
    ap.add_argument("--label-depth", type=int, default=20)
    ap.add_argument("--engine-timeout", type=float, default=60.0)
    args = ap.parse_args()

    engine = chess.engine.SimpleEngine.popen_uci(args.sf)
    games, batch = [], []
    try:
        with open(args.pgn, encoding="utf-8") as f:
            lines = [ln.strip() for ln in f if ln.strip()]
        for gi, ln in enumerate(lines):
            fen, mvstr, _res = ln.split("|")
            bd = chess.Board(fen.strip())
            ply = 0
            for uci in mvstr.split():
                if ply % args.sample_every == 0:
                    try:
                        lab = label_position(engine, bd, args.label_depth,
                                             args.engine_timeout)
                    except chess.engine.EngineTerminatedError:
                        engine = chess.engine.SimpleEngine.popen_uci(args.sf)
                        lab = None
                    if lab:
                        batch.append(lab)
                bd.push(chess.Move.from_uci(uci.strip()))
                ply += 1
            if len(batch) >= 25:
                games.append((1, batch[:25]))
                batch = batch[25:]
            if (gi + 1) % 20 == 0:
                print(f"{gi+1}/{len(lines)} партий", flush=True)
    finally:
        engine.quit()
    if batch:
        games.append((1, batch))
    write_segment(args.out, games, meta=b'{"gen":"reanalyze"}')
    total = sum(len(p) for _, p in games)
    print(f"записано: {args.out} ({len(games)} групп, {total} позиций)")


if __name__ == "__main__":
    main()

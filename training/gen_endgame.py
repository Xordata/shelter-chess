"""Эндшпильная дистилляция: случайные упрощённые позиции → метки SF (глубина 20).

Лечит слепое пятно game-дистилляции: K+R vs K и т.п. в партиях на глубине 9
почти не встречаются, а именно они решают исход партий учителя. Метки — тот же
формат, что gen_distill: policy = softmax(top-multipv, T), value = tanh(cp/300),
мат = ±1 (знак со стороны ходящего).

Пример:
  python gen_endgame.py --sf <stockfish> --out Z:/Temp/endgame_e1.ssg1 --positions 200 --seed 1
"""
import argparse
import math
import random

import chess
import chess.engine

from encode import move_idx, planes_bits, write_segment
from gen_distill import softmax

TEMPLATES = [
    # (белые доп. фигуры, чёрные доп. фигуры) — короли добавляются всегда
    ("R", ""), ("Q", ""), ("RR", ""), ("R", "P"), ("R", "PP"), ("Q", "P"),
    ("P", ""), ("PP", ""), ("PPP", ""), ("N", ""), ("B", ""), ("NB", ""),
    ("RP", ""), ("PP", "P"), ("P", "PP"), ("R", "R"), ("QR", "R"),
]

PIECE_MAP = {"P": chess.PAWN, "N": chess.KNIGHT, "B": chess.BISHOP,
             "R": chess.ROOK, "Q": chess.QUEEN}


def random_position(rng: random.Random) -> chess.Board | None:
    w, b = rng.choice(TEMPLATES)
    if rng.random() < 0.5:
        w, b = b, w  # роль сильного случая — за чёрных
    for _ in range(50):
        board = chess.Board(None)
        squares = list(chess.SQUARES)
        rng.shuffle(squares)
        wk, bk = squares[0], squares[1]
        if abs(chess.square_file(wk) - chess.square_file(bk)) <= 1 and \
           abs(chess.square_rank(wk) - chess.square_rank(bk)) <= 1:
            continue
        board.set_piece_at(wk, chess.Piece(chess.KING, chess.WHITE))
        board.set_piece_at(bk, chess.Piece(chess.KING, chess.BLACK))
        ok = True
        for color, spec in ((chess.WHITE, w), (chess.BLACK, b)):
            for ch in spec:
                for sq in squares[2:]:
                    if board.piece_at(sq) is None:
                        if ch == "P" and chess.square_rank(sq) in (0, 7):
                            continue
                        board.set_piece_at(sq, chess.Piece(PIECE_MAP[ch], color))
                        break
                else:
                    ok = False
        board.turn = rng.random() < 0.5
        board.ep_square = None
        board.set_castling_fen("")
        # is_game_over() уже покрывает недостаток материала (ничья)
        if ok and board.is_valid() and not board.is_game_over():
            return board
    return None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--sf", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--positions", type=int, default=200)
    ap.add_argument("--label-depth", type=int, default=20)
    ap.add_argument("--multipv", type=int, default=1)
    ap.add_argument("--softmax-t", type=float, default=1.0)
    ap.add_argument("--value-k", type=float, default=300.0)
    ap.add_argument("--engine-timeout", type=float, default=60.0)
    ap.add_argument("--pv-depth", type=int, default=6,
                    help="сколько позиций вдоль PV SF разметить сверх корня (0 — только корень)")
    ap.add_argument("--seed", type=int, default=0)
    args = ap.parse_args()

    rng = random.Random(args.seed)
    engine = chess.engine.SimpleEngine.popen_uci(args.sf)
    games, batch = [], []

    def analyse(bd):
        return engine.analyse(
            bd, chess.engine.Limit(depth=args.label_depth,
                                   time=args.engine_timeout),
            multipv=args.multipv)

    def label(bd):
        """Метка одной позиции в batch; True если позиция помечена."""
        infos = analyse(bd)
        scores, idxs, mate_d = [], [], None
        for info in infos:
            pv = info.get("pv")
            if not pv:
                continue
            sc = info["score"].pov(bd.turn)
            if sc.is_mate():
                if mate_d is None:
                    mate_d = sc.mate()
                scores.append(10000 if sc.mate() > 0 else -10000)
            else:
                scores.append(sc.score())
            idxs.append(move_idx(pv[0]))
        if not idxs:
            return False
        probs = softmax(scores, args.softmax_t)
        merged = {}
        for idx, p in zip(idxs, probs):
            merged[idx] = merged.get(idx, 0.0) + p
        policy = sorted(merged.items())
        s0 = scores[0]
        if mate_d is not None:
            # дистанция до мата: mate-in-d -> 1 - d/100 (MCTS топкороче)
            value = math.copysign(1.0 - min(abs(mate_d), 60) / 100.0, mate_d)
        else:
            value = math.tanh(s0 / args.value_k)
        batch.append((planes_bits(bd), policy, value, idxs[0]))
        return idxs[0], infos[0].get("pv") or []

    try:
        for i in range(args.positions):
            board = random_position(rng)
            if board is None:
                continue
            try:
                res = label(board)
                if res is False:
                    continue
                # путь техники: размечаем позиции вдоль PV SF (матевые последовательности)
                if args.pv_depth:
                    bd = board.copy()
                    _, pv = res
                    for mv in pv[:args.pv_depth]:
                        if not bd.is_legal(mv):
                            break
                        bd.push(mv)
                        if bd.is_game_over():
                            break
                        if label(bd) is False:
                            break
            except chess.engine.EngineTerminatedError:
                print(f"  SF упал на ply {i}, перезапуск", flush=True)
                engine = chess.engine.SimpleEngine.popen_uci(args.sf)
                continue
            while len(batch) >= 25:
                games.append((1, batch[:25]))
                batch = batch[25:]
                print(f"{len(games)} групп ({i+1} корней)", flush=True)
    finally:
        engine.quit()
    if batch:
        games.append((1, batch))
    write_segment(args.out, games,
                  meta=f'{{"gen":"endgame","sf_depth":{args.label_depth},"seed":{args.seed}}}'.encode())
    total = sum(len(p) for _, p in games)
    print(f"записано: {args.out} ({len(games)} групп, {total} позиций)")


if __name__ == "__main__":
    main()

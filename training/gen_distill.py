"""Бутстрап-датасет: дистилляция Stockfish в сегмент SSG1.

Партии SF vs SF на малой глубине; каждые `--sample-every` полуходов — метка
multipv на `--label-depth`: policy = softmax по очкам top-N (T в сантипешках),
value = tanh(cp/300) со стороны ходящего.

Пример:
  python training/gen_distill.py --sf Z:/Temp/sf/stockfish/stockfish-windows-x86-64-universal.exe \
      --out Z:/Temp/distill.ssg1 --games 4 --game-depth 9 --label-depth 14
"""
import argparse
import math
import random
from collections import Counter

import chess
import chess.engine

from encode import PLANES, move_idx, planes_bits, write_segment


def softmax(scores, t):
    m = max(scores)
    exps = [math.exp((s - m) / t) for s in scores]
    z = sum(exps)
    return [e / z for e in exps]


def _limit(depth, wall):
    """Лимит поиска: depth + страховка по wall-clock (UCI 'go time … depth …' —
    движок останавливается по первому достигнутому лимиту). Страховка от
    зависших поисков, которые молча съедали часы."""
    if wall and wall > 0:
        return chess.engine.Limit(depth=depth, time=wall)
    return chess.engine.Limit(depth=depth)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--sf", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--games", type=int, default=4)
    ap.add_argument("--game-depth", type=int, default=9)
    ap.add_argument("--label-depth", type=int, default=14)
    ap.add_argument("--multipv", type=int, default=5)
    ap.add_argument("--sample-every", type=int, default=2)
    ap.add_argument("--max-plies", type=int, default=160)
    ap.add_argument("--softmax-t", type=float, default=40.0)
    ap.add_argument("--value-k", type=float, default=300.0)
    ap.add_argument("--random-open", type=int, default=8,
                    help="полуходов случайных легальных ходов в начале (ветвление партий)")
    ap.add_argument("--engine-timeout", type=float, default=60.0,
                    help="wall-clock страховка на один поиск (UCI time вместе с depth); 0 = выключить")
    ap.add_argument("--mate-only", action="store_true",
                    help="сэмплировать только позиции, где SF видит форсированный мат")
    ap.add_argument("--mate-max", type=int, default=12,
                    help="макс. дистанция до мата (полуходов) для --mate-only")
    ap.add_argument("--seed", type=int, default=0)
    args = ap.parse_args()

    engine = chess.engine.SimpleEngine.popen_uci(args.sf)
    try:
        games = play_all(engine, args)
    finally:
        engine.quit()
    write_segment(args.out, games,
                  meta=f'{{"gen":"distill","sf_depth":{args.label_depth},"seed":{args.seed}}}'.encode())
    total = sum(len(p) for _, p in games)
    print(f"записано: {args.out} ({len(games)} игр, {total} позиций)")


def play_all(engine, args):
    rng = random.Random(args.seed)
    games = []
    for g in range(args.games):
        board = chess.Board()
        for _ in range(args.random_open):
            if board.is_game_over():
                break
            board.push(rng.choice(list(board.legal_moves)))
        samples = []  # (bits, policy, value, move_idx) — move заполняем после play
        while not board.is_game_over() and len(samples) * args.sample_every < args.max_plies:
            ply = len(board.move_stack)
            sampled = ply % args.sample_every == 0
            if sampled:
                infos = engine.analyse(
                    board, _limit(args.label_depth, args.engine_timeout),
                    multipv=args.multipv)
                scores, idxs = [], []
                mate_dtm = None  # знаковое расстояние до мата со стороны хода (+ = матуем мы)
                for info in infos:
                    pv = info.get("pv")
                    if not pv:
                        continue
                    sc = info["score"].pov(board.turn)
                    if mate_dtm is None and sc.is_mate():
                        mate_dtm = sc.mate()
                    scores.append(sc.score(mate_score=10000))
                    idxs.append(move_idx(pv[0]))
                if idxs and (not args.mate_only or
                             (mate_dtm is not None and abs(mate_dtm) <= args.mate_max)):
                    probs = softmax(scores, args.softmax_t)
                    # слить дубли (разные pv с одним первым ходом не бывают, но на всякий)
                    merged = Counter()
                    for i, p in zip(idxs, probs):
                        merged[i] += p
                    policy = [(i, p) for i, p in sorted(merged.items())]
                    if mate_dtm is not None:
                        # расстояние-осведомлённая value: ±(0.90 + 0.10·e^(-dtm/6));
                        # пол 0.90 ≈ насыщение tanh при крупном материальном перевесе,
                        # градиент по dtm учит предпочитать быстрый мат
                        value = math.copysign(
                            0.90 + 0.10 * math.exp(-min(abs(mate_dtm), 40) / 6.0),
                            mate_dtm)
                    else:
                        value = math.tanh(scores[0] / args.value_k)
                    samples.append([planes_bits(board), policy, value, 0])
            mv = engine.play(board, _limit(args.game_depth, args.engine_timeout)).move
            if sampled and samples:
                samples[-1][3] = move_idx(mv)
            board.push(mv)
        result = 1
        if board.is_checkmate():
            result = 2 if board.turn == chess.WHITE else 0
        games.append((result, [tuple(s) for s in samples]))
        print(f"игра {g}: plies={len(board.move_stack)} позиций={len(samples)} result={result}", flush=True)
    return games


if __name__ == "__main__":
    main()

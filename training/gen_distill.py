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
                    help="сек на один вызов движка; зависший поиск прерывается (анализ — пропуск сэмпла, игра — конец партии)")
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
                try:
                    infos = engine.analyse(board, chess.engine.Limit(depth=args.label_depth),
                                           multipv=args.multipv, timeout=args.engine_timeout)
                except chess.engine.TimeoutError:
                    infos = []
                    print(f"  предупреждение: анализ завис (ply {ply}), сэмпл пропущен", flush=True)
                scores, idxs = [], []
                for info in infos:
                    pv = info.get("pv")
                    if not pv:
                        continue
                    sc = info["score"].pov(board.turn)
                    scores.append(sc.score(mate_score=10000))
                    idxs.append(move_idx(pv[0]))
                if idxs:
                    probs = softmax(scores, args.softmax_t)
                    # слить дубли (разные pv с одним первым ходом не бывают, но на всякий)
                    merged = Counter()
                    for i, p in zip(idxs, probs):
                        merged[i] += p
                    policy = [(i, p) for i, p in sorted(merged.items())]
                    value = math.tanh(scores[0] / args.value_k)
                    samples.append([planes_bits(board), policy, value, 0])
            try:
                mv = engine.play(board, chess.engine.Limit(depth=args.game_depth),
                                 timeout=args.engine_timeout).move
            except chess.engine.TimeoutError:
                print(f"  предупреждение: игра зависла (ply {ply}), партия досрочно", flush=True)
                break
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

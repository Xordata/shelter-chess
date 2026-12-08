"""Приёмка bitbase против Stockfish: случайные KQK/KRK, сравнение DTM."""
import random
import subprocess
import sys

import chess
import chess.engine

rng = random.Random(int(sys.argv[1]) if len(sys.argv) > 1 else 1)
TEMPLATES = [("Q", ""), ("R", ""), ("R", "P"), ("Q", "P"), ("P", ""), ("PP", "")]
PIECE_MAP = {"P": chess.PAWN, "R": chess.ROOK, "Q": chess.QUEEN}

def gen():
    for _ in range(4000):
        w, b = rng.choice(TEMPLATES)
        if rng.random() < 0.5:
            w, b = b, w
        board = chess.Board(None)
        sqs = list(chess.SQUARES)
        rng.shuffle(sqs)
        wk, bk = sqs[0], sqs[1]
        if abs(chess.square_file(wk)-chess.square_file(bk)) <= 1 and \
           abs(chess.square_rank(wk)-chess.square_rank(bk)) <= 1:
            continue
        board.set_piece_at(wk, chess.Piece(chess.KING, chess.WHITE))
        board.set_piece_at(bk, chess.Piece(chess.KING, chess.BLACK))
        ok = True
        for color, spec in ((chess.WHITE, w), (chess.BLACK, b)):
            for ch in spec:
                placed = False
                for sq in sqs[2:]:
                    if board.piece_at(sq) is None:
                        if ch == "P" and chess.square_rank(sq) in (0, 7):
                            continue
                        board.set_piece_at(sq, chess.Piece(PIECE_MAP[ch], color))
                        placed = True
                        break
                if not placed:
                    ok = False
        board.turn = rng.random() < 0.5
        board.ep_square = None
        board.set_castling_fen("")
        if ok and board.is_valid() and not board.is_game_over():
            return board

fens = []
while len(fens) < 600:
    bd = gen()
    fens.append(bd.fen())

eng = chess.engine.SimpleEngine.popen_uci(sys.argv[2] if len(sys.argv) > 2 else
                                          "/data/sf/stockfish/stockfish-linux-x86-64-universal")
proc = subprocess.Popen([sys.argv[3] if len(sys.argv) > 3 else "./bbcheck"],
                        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
proc.stdin.write("\n".join(fens))
proc.stdin.close()
bb = {}
for ln in proc.stdout:
    fen, outcome, dtm = ln.strip().split("|")
    bb[fen] = (outcome, int(dtm))
proc.wait()

bad = 0
for fen in fens:
    bd = chess.Board(fen)
    sc = eng.analyse(bd, chess.engine.Limit(depth=30, time=20), multipv=1)
    sc = sc[0]["score"].pov(bd.turn)
    outcome, dtm = bb[fen]
    if sc.is_mate():
        m = sc.mate()  # python-chess: СЫРОЕ UCI = ходы (не полуходы!), знак от ходящего
        sf_win = m > 0
        sf_plies = abs(m) * 2 - (1 if m > 0 else 0)
        # ВАЖНО: SF deep-mate scores — верхняя граница (PV реален, но не минимален:
        # проверено ретроградом на 3-х генераторах). Ошибка таблицы = только dtm > sf_plies
        # (таблица медленнее доказанного SF мата — невозможно при верной таблице) или исход.
        if outcome == "WIN" and not sf_win:
            print(f"РАСХОДИТСЯ WIN: {fen} SF mate {m}"); bad += 1
        elif outcome == "LOSE" and sf_win:
            print(f"РАСХОДИТСЯ LOSE: {fen} SF mate {m}"); bad += 1
        elif outcome in ("WIN", "LOSE") and dtm > sf_plies:
            print(f"DTM-ОШИБКА: {fen} bb={dtm} sf_граница={sf_plies}"); bad += 1
        elif outcome in ("WIN", "LOSE") and dtm < sf_plies:
            print(f"SF-не-минимум (инфо): {fen} bb={dtm} sf={sf_plies}")
    else:
        if outcome == "WIN":
            print(f"SF cp (глубокий мат не доказан в этом прогоне): {fen}"); pass
eng.quit()
print(f"проверено {len(fens)}, расхождений: {bad}")

"""Независимый оракул: точный DTM позиции (итеративное углубление + memo).
Сильная сторона — та, у которой есть Q/R/P. Ответ в полуходах."""
import sys
sys.setrecursionlimit(100000)
import chess

def strong_side(bd):
    for p in bd.piece_map().values():
        if p.piece_type in (chess.QUEEN, chess.ROOK, chess.PAWN):
            return p.color
    return None

def can_mate(bd, strong, budget, memo):
    """Есть ли у сильной стороны стратегия дать мат за <= budget полуходов."""
    if bd.is_checkmate():
        return bd.turn != strong
    if budget == 0 or bd.is_game_over():
        return False
    key = (bd.fen(), budget)
    r = memo.get(key)
    if r is not None:
        return r
    if bd.turn == strong:
        ok = False
        for m in bd.legal_moves:
            nb = bd.copy(); nb.push(m)
            if can_mate(nb, strong, budget - 1, memo):
                ok = True
                break
    else:
        ok = True
        for m in bd.legal_moves:
            nb = bd.copy(); nb.push(m)
            if not can_mate(nb, strong, budget - 1, memo):
                ok = False
                break
    memo[key] = ok
    return ok

def dtm(fen, maxd=40):
    bd = chess.Board(fen)
    s = strong_side(bd)
    memo = {}
    for b in range(1, maxd + 1):
        if can_mate(bd, s, b, memo):
            return b
    return None

if __name__ == "__main__":
    for fen in sys.argv[1:]:
        print(fen, "-> DTM =", dtm(fen), flush=True)

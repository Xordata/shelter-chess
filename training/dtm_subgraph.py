"""Точный DTM позиции: ретроград по уровням на достижимом подграфе.
Генератор ходов — python-chess (третий, независимый от обоих Go)."""
import sys
from collections import deque
import chess

def state_of(bd):
    wk = bk = p = None
    ppc = None
    for sq, pc in bd.piece_map().items():
        if pc.piece_type == chess.KING:
            if pc.color == chess.WHITE:
                wk = sq
            else:
                bk = sq
        else:
            p = sq
            ppc = pc
    return (wk, bk, p, ppc, bd.turn)

def board_for(st):
    wk, bk, p, ppc, turn = st
    bd = chess.Board(None)
    bd.set_piece_at(wk, chess.Piece(chess.KING, chess.WHITE))
    bd.set_piece_at(bk, chess.Piece(chess.KING, chess.BLACK))
    bd.set_piece_at(p, ppc)
    bd.turn = turn
    bd.set_castling_fen("")
    bd.ep_square = None
    return bd

def solve(fen):
    root = chess.Board(fen)
    strong = None
    for pc in root.piece_map().values():
        if pc.piece_type in (chess.QUEEN, chess.ROOK, chess.PAWN):
            strong = pc.color
    root_st = state_of(root)
    # 1) BFS достижимых нетерминальных состояний
    kids = {}
    seen = {root_st}
    dq = deque([root_st])
    while dq:
        st = dq.popleft()
        bd = board_for(st)
        ch = []
        for m in bd.legal_moves:
            nb = bd.copy(); nb.push(m)
            if nb.is_checkmate():
                ch.append(("M", None))
            elif nb.is_game_over():
                ch.append(("D", None))
            else:
                cst = state_of(nb)
                ch.append(("S", cst))
                if cst not in seen:
                    seen.add(cst)
                    dq.append(cst)
        kids[st] = (ch, bd.turn == strong)
    # 2) уровни DTM: атакуущий — min(1+дети), защитник — max(1+дети), все дети должны быть выигр.
    dtm = {}
    for k in range(1, 81):
        changed = False
        for st, (ch, atk) in kids.items():
            if st in dtm or not ch:
                continue
            if atk:
                if k == 1 and any(x[0] == "M" for x in ch):
                    dtm[st] = k; changed = True
                elif k > 1 and any(x[0] == "S" and dtm.get(x[1]) == k - 1 for x in ch):
                    dtm[st] = k; changed = True
            else:
                if any(x[0] == "D" for x in ch):
                    continue
                vals = [dtm.get(x[1]) for x in ch if x[0] == "S"]
                if len(vals) == len(ch) and vals and all(v is not None for v in vals) and max(vals) == k - 1:
                    dtm[st] = k; changed = True
            if root_st in dtm:
                return dtm[root_st], len(kids)
        if not changed:
            return None, len(kids)
    return None, len(kids)

if __name__ == "__main__":
    for fen in sys.argv[1:]:
        r, n = solve(fen)
        print(fen, "-> DTM =", r if r is not None else "DRAW/не решён", f"(подграф {n})", flush=True)

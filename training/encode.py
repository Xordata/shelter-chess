"""Кодирование плоскостей v0 (зеркало mcts.Planes) и запись SSG1 (зеркало internal/segments).

Сверка энкодера с Go — test_encode.py (через cmd/planedump).
"""
import struct
import zlib

import chess

ALL64 = (1 << 64) - 1
PLANES = 17
_PIECES = [chess.PAWN, chess.KNIGHT, chess.BISHOP, chess.ROOK, chess.QUEEN, chess.KING]


def planes_bits(board):
    """chess.Board → 17 uint64. Конвенция pos = rank*8+file (a1=0) — как Go Pos64
    и индексы полей python-chess. Порядок плоскостей: белые P N B R Q K (0–5),
    чёрные (6–11), ход чёрных (12), рокировки K Q k q (13–16)."""
    bits = [0] * PLANES
    for color in (chess.WHITE, chess.BLACK):
        base = 0 if color == chess.WHITE else 6  # в python-chess BLACK=0, WHITE=1!
        for pi, pc in enumerate(_PIECES):
            for sq in board.pieces(pc, color):
                bits[base + pi] |= 1 << sq
    if board.turn == chess.BLACK:
        bits[12] = ALL64
    if board.has_kingside_castling_rights(chess.WHITE):
        bits[13] = ALL64
    if board.has_queenside_castling_rights(chess.WHITE):
        bits[14] = ALL64
    if board.has_kingside_castling_rights(chess.BLACK):
        bits[15] = ALL64
    if board.has_queenside_castling_rights(chess.BLACK):
        bits[16] = ALL64
    return bits


def move_idx(move):
    """from64*64+to64 (pos = rank*8+file, a1=0); промоушн-фигура теряется — v0."""
    return move.from_square * 64 + move.to_square


def write_segment(path, games, meta=b""):
    """games: [(result 0|1|2, [(bits, [(idx,prob)], value, move_idx)])]."""
    buf = bytearray(b"SSG1" + struct.pack("<I", 1))
    buf += struct.pack("<3I", PLANES, len(games), len(meta))
    buf += meta
    for result, positions in games:
        buf += bytes([result]) + struct.pack("<I", len(positions))
        for bits, policy, value, mv in positions:
            assert len(bits) == PLANES
            buf += struct.pack("<17Q", *bits)
            buf += struct.pack("<H", len(policy))
            for idx, p in policy:
                buf += struct.pack("<Hf", idx, p)
            buf += struct.pack("<fH", value, mv)
    buf += struct.pack("<I", zlib.crc32(bytes(buf)))
    with open(path, "wb") as f:
        f.write(bytes(buf))

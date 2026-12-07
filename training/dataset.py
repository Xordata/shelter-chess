"""SSG1 → тензоры обучения (плоскости уже упакованы воркером — только распаковка)."""
import glob

import numpy as np
import torch

from read_segment import read_segment


def load_segments(pattern):
    """glob по сегментам → (X [N,P,8,8] f32, Pi [N,4096] f32, V [N] f32).

    Дедуп по байтам плоскостей: дубликаты позиций (пересечения сегментов,
    повторные генерации) считаются один раз.
    """
    xs, pis, vs = [], [], []
    seen = set()
    dup = 0
    planes = None
    for path in sorted(glob.glob(pattern)):
        with open(path, "rb") as f:
            data = f.read()
        pl, _meta, games = read_segment(data)
        if planes is None:
            planes = pl
        assert pl == planes, "смешанные геометрии плоскостей в датасете"
        for _res, positions in games:
            for bits, policy, value, _move in positions:
                key = np.asarray(bits, dtype="<u8").tobytes()
                if key in seen:
                    dup += 1
                    continue
                seen.add(key)
                raw = np.unpackbits(
                    np.array(bits, dtype="<u8").view(np.uint8), bitorder="little"
                ).astype(np.float32)
                xs.append(raw.reshape(planes, 8, 8))
                pi = np.zeros(4096, dtype=np.float32)
                for idx, p in policy:
                    pi[idx] += p
                s = pi.sum()
                if s > 0:
                    pi /= s
                pis.append(pi)
                vs.append(value)
    if planes is None:
        raise ValueError("нет сегментов по шаблону " + pattern)
    if dup:
        print(f"дедуп: пропущено дублей позиций: {dup}")
    return (torch.from_numpy(np.stack(xs)),
            torch.from_numpy(np.stack(pis)),
            torch.from_numpy(np.array(vs, dtype=np.float32)))

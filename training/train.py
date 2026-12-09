"""Обучение сети на сегментах SSG1 + экспорт SCH1.

Пример (на тренажёре):
  python train.py --data '/data/replay/segments/*.ssg1' --epochs 3 \
      --batch 256 --out /data/models/teacher.sch1 [--init /data/models/prev.sch1]
"""
import argparse

import torch
import torch.nn.functional as F
from torch.utils.data import DataLoader, TensorDataset

from dataset import load_segments
from model import Net, load_sch1
from sch1_io import export_sch1


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True, help="glob сегментов SSG1")
    ap.add_argument("--out", required=True, help="файл SCH1 на выходе")
    ap.add_argument("--init", help="стартовые веса SCH1 (дообучение)")
    ap.add_argument("--planes", type=int, default=17)
    ap.add_argument("--channels", type=int, default=96)
    ap.add_argument("--blocks", type=int, default=6)
    ap.add_argument("--headch", type=int, default=16)
    ap.add_argument("--heads", type=int, default=0,
                    help="v2: голов внимания в attn-блоке после ствола (0 = чистый conv v1)")
    ap.add_argument("--epochs", type=int, default=1)
    ap.add_argument("--batch", type=int, default=256)
    ap.add_argument("--lr", type=float, default=2e-3)
    ap.add_argument("--vloss", type=float, default=1.0, help="вес MSE value")
    args = ap.parse_args()

    x, pi, v = load_segments(args.data)
    print(f"позиций: {x.shape[0]}, плоскостей: {x.shape[1]}")
    if args.init:
        net, geo = load_sch1(args.init)
        assert geo[1:] == (args.channels, args.blocks, args.headch), "геометрия --init не совпала"
        assert getattr(net, "heads", 0) == args.heads, "heads у --init не совпал с --heads"
    else:
        net = Net(args.planes, args.channels, args.blocks, args.headch, args.heads)
    dl = DataLoader(TensorDataset(x, pi, v), batch_size=args.batch, shuffle=True,
                    num_workers=2, pin_memory=False)
    opt = torch.optim.AdamW(net.parameters(), lr=args.lr, weight_decay=1e-4)
    sched = torch.optim.lr_scheduler.OneCycleLR(
        opt, max_lr=args.lr, total_steps=args.epochs * len(dl) + 1)
    net.train()
    step = 0
    for ep in range(args.epochs):
        tot_p = tot_v = n = 0
        for bx, bp, bv in dl:
            pol, val = net(bx)
            # CE по разреженной цели: (p * logsoftmax).sum
            loss_p = -(bp * F.log_softmax(pol, dim=1)).sum(1).mean()
            loss_v = F.mse_loss(val, bv)
            loss = loss_p + args.vloss * loss_v
            opt.zero_grad()
            loss.backward()
            torch.nn.utils.clip_grad_norm_(net.parameters(), 1.0)
            opt.step()
            sched.step()
            step += 1
            tot_p += loss_p.item() * bx.shape[0]
            tot_v += loss_v.item() * bx.shape[0]
            n += bx.shape[0]
            if step % 50 == 0:
                print(f"ep{ep} step{step} policy_ce={tot_p/n:.4f} value_mse={tot_v/n:.5f}")
    net.eval()
    with torch.no_grad():
        pol, val = net(x[:4])
    data = export_sch1(args.planes, args.channels, args.blocks, args.headch,
                       net.to_sch1_layers())
    with open(args.out, "wb") as f:
        f.write(data)
    print(f"экспорт: {args.out} ({len(data)} байт)")


if __name__ == "__main__":
    main()

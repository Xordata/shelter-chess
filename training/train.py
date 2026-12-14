"""Обучение сети на сегментах SSG1 + экспорт SCH1.

Пример (на тренажёре):
  python train.py --data '/data/replay/segments/*.ssg1' --epochs 3 \
      --batch 256 --out /data/models/teacher.sch1 [--init /data/models/prev.sch1]

Чекпоинты (страховка от ребута на середине длинного прогона):
  --ckpt-every 25   каждые 25 эпох атомарно пишет <out>.pt (веса+AdamW+OneCycleLR+
                    номер эпохи) и <out>.ckpt (свежий usable SCH1);
  --resume <out>.pt продолжает обучение с чекпоинта — ОБЯЗАТЕЛЬНО с теми же
                    --epochs/--data/геометрией, что и исходный прогон
                    (OneCycleLR пересчитывается по полному total_steps).
"""
import argparse
import os

import torch
import torch.nn.functional as F
from torch.utils.data import DataLoader, TensorDataset

from dataset import load_segments
from model import Net, load_sch1
from sch1_io import export_sch1


def atomic_write(path, data):
    tmp = path + ".tmp"
    with open(tmp, "wb") as f:
        f.write(data)
    os.replace(tmp, path)


def export_net(net, args, path):
    data = export_sch1(args.planes, args.channels, args.blocks, args.headch,
                       net.to_sch1_layers())
    atomic_write(path, data)
    return len(data)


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
    ap.add_argument("--ckpt-every", type=int, default=0,
                    help="каждые N эпох писать <out>.pt и <out>.ckpt (0 = выкл)")
    ap.add_argument("--resume", help="продолжить с <out>.pt чекпоинта")
    args = ap.parse_args()

    x, pi, v = load_segments(args.data)
    print(f"позиций: {x.shape[0]}, плоскостей: {x.shape[1]}")
    geo = (args.planes, args.channels, args.blocks, args.headch, args.heads)
    ck = None
    if args.resume:
        ck = torch.load(args.resume, map_location="cpu")
        assert ck.get("geo") == geo, f"геометрия в --resume не совпала: {ck.get('geo')}"
        net = Net(*geo)
        net.load_state_dict(ck["model"])
    elif args.init:
        net, g = load_sch1(args.init)
        assert g[1:] == (args.channels, args.blocks, args.headch), "геометрия --init не совпала"
        assert getattr(net, "heads", 0) == args.heads, "heads у --init не совпал с --heads"
    else:
        net = Net(args.planes, args.channels, args.blocks, args.headch, args.heads)
    dl = DataLoader(TensorDataset(x, pi, v), batch_size=args.batch, shuffle=True,
                    num_workers=2, pin_memory=False)
    opt = torch.optim.AdamW(net.parameters(), lr=args.lr, weight_decay=1e-4)
    sched = torch.optim.lr_scheduler.OneCycleLR(
        opt, max_lr=args.lr, total_steps=args.epochs * len(dl) + 1)
    start_ep, step = 0, 0
    if ck is not None:
        opt.load_state_dict(ck["opt"])
        sched.load_state_dict(ck["sched"])
        start_ep, step = ck["epoch"], ck["step"]
        print(f"resume: с эпохи {start_ep} (step {step})")
    net.train()
    for ep in range(start_ep, args.epochs):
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
        if args.ckpt_every and (ep + 1) % args.ckpt_every == 0 and ep + 1 < args.epochs:
            tmp = args.out + ".pt.tmp"
            torch.save({"model": net.state_dict(), "opt": opt.state_dict(),
                        "sched": sched.state_dict(), "epoch": ep + 1,
                        "step": step, "geo": geo}, tmp)
            os.replace(tmp, args.out + ".pt")
            sz = export_net(net, args, args.out + ".ckpt")
            print(f"ckpt: ep{ep + 1} sch1 {sz} байт → {args.out}.ckpt/.pt")
    net.eval()
    with torch.no_grad():
        pol, val = net(x[:4])
    print(f"экспорт: {args.out} ({export_net(net, args, args.out)} байт)")


if __name__ == "__main__":
    main()

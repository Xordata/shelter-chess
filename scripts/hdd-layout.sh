#!/usr/bin/env bash
# Разметка внешнего HDD под артефакты обучения Shelter Chess (395, Ubuntu).
#
# Предусловия:
#   - Диск CMR (IronWolf / WD Red Plus / Exos), НЕ SMR.
#   - Отформатирован в ext4 и смонтирован в /data с noatime, например в /etc/fstab:
#       UUID=<uuid> /data ext4 defaults,noatime,nofail 0 2
#   - swap-файл на HDD (страховка от OOM, бьёт по диску редко):
#       sudo fallocate -l 2G /data/swapfile && sudo chmod 600 /data/swapfile \
#         && sudo mkswap /data/swapfile && sudo swapon /data/swapfile
set -euo pipefail

DATA="${1:-/data}"

if [ ! -d "$DATA" ]; then
	echo "ERR: $DATA не существует (смонтирован HDD?)" >&2
	exit 1
fi

mkdir -p \
	"$DATA/selfplay/segments" \
	"$DATA/replay/segments" \
	"$DATA/checkpoints" \
	"$DATA/models" \
	"$DATA/exports" \
	"$DATA/logs" \
	"$DATA/incoming/workers" \
	"$DATA/tmp"

# Кэши тулчейна — тоже на HDD, беречь NVMe.
echo "# добавить в ~/.profile пользователя-тренера:"
echo "export PIP_CACHE_DIR=$DATA/tmp/pip"
echo "export TORCH_HOME=$DATA/tmp/torch"
echo "export TMPDIR=$DATA/tmp"

echo "OK: структура $DATA готова:"
find "$DATA" -maxdepth 2 -type d | sort

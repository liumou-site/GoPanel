#!/bin/sh
# 拆分 gosec 扫描：先扫描除 store 外的全部包，再单独扫描 store。
# gosec 在单进程内并发加载大量包时，store 这样的大包会被加载成残缺包，
# 表现为大量 undefined 符号；拆成两个进程即可完整各自加载。
set -e
CONCURRENCY="${1:-8}"
gosec -quiet -concurrency="$CONCURRENCY" -exclude-dir=internal/service/store ./...
gosec -quiet -concurrency="$CONCURRENCY" ./internal/service/store

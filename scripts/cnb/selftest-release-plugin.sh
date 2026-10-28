#!/usr/bin/env bash
# ============================================================
#  release-plugin.sh 的行为自测（假引擎 + 假 CLI，零网络、零真实上传）
#
#  为什么要有它：上传这段逻辑在本仓库一个仓库里先后长过三版
#  （本地拼 API → 缺件就地补 → 交插件），每轮的 CI 断言都只查「关键字在不在」，
#  于是三次翻车是同一个形状 —— 关键字都对，行为不对：
#    · 插件 exit 1 却被判成成功（PIPESTATUS 被下一条命令覆盖）；
#    · 上传日志明明有收尾标记，校验说没打到（正则把 `[...]` 当字符类）；
#    · 版本 id 取不到（sed 字符类里两个连续引号整行不匹配）；
#    · 附件清单传成空串（`-e K=V` 在部分 sh 里不给该名字定义变量）。
#  这四条**都只有在真跑一遍时才会现身**，所以这份自测判的是退出码，不是文本。
#
#  用法：bash scripts/cnb/selftest-release-plugin.sh
#  退出码：0 = 8 条分支行为都符合预期；1 = 有分支不符合
#  ⚠️ 只依赖 bash + coreutils，不需要 docker / node / cnb，也不碰真仓库。
# ============================================================
set -u
# ⚠️ 工作目录带 PID：CI 上多条流水线同机并发时，固定目录会互相踩
WORK="${RELEASE_PLUGIN_SELFTEST_DIR:-${TMPDIR:-/tmp}/rp-selftest.$$}"
rm -rf "$WORK"; mkdir -p "$WORK/dist" "$WORK/bin"
printf 'hello' > "$WORK/dist/A.txt"
printf 'world' > "$WORK/dist/B.txt"
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
RP_PLUGIN_LIB="$SELF_DIR/release-plugin.sh"
[ -f "$RP_PLUGIN_LIB" ] || { echo "❌ 找不到被测脚本：$RP_PLUGIN_LIB" >&2; exit 1; }
export RP_PLUGIN_LIB
RC_ALL=0
chk() { # chk <期望rc> <实际rc> <名字>
  if [ "$1" = "$2" ]; then printf '  ✅ %s（rc=%s）\n' "$3" "$2"
  else printf '  ❌ %s（期望 %s，实际 %s）\n' "$3" "$1" "$2"; RC_ALL=1; fi
}

# 假引擎：info/ie inspect 通过；run 按 PLUGIN_TYPE 出不同输出
cat > "$WORK/engine.sh" <<'EOS2'
#!/usr/bin/env bash
case "$1" in
info) exit 0 ;;
image) echo "    Entrypoint=[\"/plugins/dist/entrypoint.js\"] Os/Arch=linux/amd64"; exit 0 ;;
run)
	case "${PLUGIN_TYPE:-}" in
	DELETE)
		if [ "${FAKE_DELETE:-ok}" = "ok" ]; then echo "已删除"; exit 0
		elif [ "${FAKE_DELETE}" = "absent" ]; then echo "附件不存在"; exit 1
		else echo "boom"; exit 1; fi ;;
	UPLOAD)
		# 假插件照抄真插件的判定口径：清单字符串与「相对 cwd 的 displayPath」
		# 逐字比对（micromatch 当 glob 用，但字面串就是相等匹配）。
		# FAKE_STRICT=1 时只认 dist/<名> 形态 —— 裸文件名一个都不认，
		# 与 ISSUE #219 现场（cj 打印「检测到文件：[]」后退出码 0）一致。
		if [ "${FAKE_STRICT:-0}" = "1" ]; then
			_hit=""
			for _p in $(printf '%s' "${PLUGIN_ATTACHMENTS:-}" | tr -d '[]"' | tr ',' ' '); do
				case "$_p" in dist/*) _hit=1 ;; esac
			done
			if [ -z "$_hit" ]; then
				echo "检测到文件： []"; echo "检测不到上传文件，结束上传"; exit 0
			fi
		fi
		if [ "${FAKE_UPLOAD:-ok}" = "ok" ]; then
			# 照抄 2026-10-28 现场真插件的输出形态（cnb-jjk-1k60p73r0-002）：
			# 逐文件打「<附件名>：上传成功」，收尾只打「结束上传」——
			# 镜像同步后**不再打「[上传完成]」**，判定必须能靠成功行放行。
			for _p in $(printf '%s' "${PLUGIN_ATTACHMENTS:-}" | tr -d '[]"' | tr ',' ' '); do
				if [ -n "$_p" ]; then echo "$_p：上传成功"; fi
			done
			echo "结束上传"; exit 0
		else echo "上传炸了"; exit 1; fi ;;
	esac ;;
esac
exit 0
EOS2
chmod +x "$WORK/engine.sh"

# 假 cnb CLI：版本存在与否 + 附件清单由 FAKE_* 决定
#  ⚠️ heredoc 用引号（不展开），所以「已创建」标记走调用时传入的环境变量
cat > "$WORK/bin/cnb" <<'EOS2'
#!/usr/bin/env bash
[ "$1" = "releases" ] || exit 0
case "$2" in
get-release-by-tag)
	[ -f "${RP_SELFTEST_STATE:-/tmp/.rp-state}" ] || { printf 'status: 404\n'; exit 0; }
	# --verbose 打 JSON，不带时打 YAML —— 两种渲染都得能被抠出 id（ISSUE #217）
	#  ⚠️ 两种渲染是**同一份事实**：附件清单在 YAML 里是紧凑写法、
	#     在 JSON 里是对象数组。别只改一条分支，否则回读校验会以为「一个附件都没有」。
	_is_verbose=0
	case " $* " in *" --verbose "*) _is_verbose=1 ;; esac
	if [ "$_is_verbose" = "1" ]; then
		if [ "${FAKE_ASSETS:-ok}" = "ok" ]; then
			printf '{\n  "status": 200,\n  "data": {\n    "id": "42",\n'
			printf '    "assets": [\n      { "id": "999", "name": "A.txt" },\n      { "id": "998", "name": "B.txt" }\n    ]\n  }\n}\n'
		else
			printf '{\n  "status": 200,\n  "data": {\n    "id": "42",\n    "assets": []\n  }\n}\n'
		fi
		exit 0
	fi
	printf 'data:\n  id: "42"\n'
	[ "${FAKE_ASSETS:-ok}" = "ok" ] || exit 0
	printf '  assets[2]{name,path}:\n    A.txt,/A.txt,99\n    B.txt,/B.txt,88\n'
		printf '  name: "A.txt"\n'
		printf '  name: "B.txt"\n'
	;;
post-release) touch "${RP_SELFTEST_STATE:-/tmp/.rp-state}" ;;
patch-release) : ;;
esac
exit 0
EOS2
chmod +x "$WORK/bin/cnb"

# 拉镜像跳板：真实现要 docker，自测里 stub 成「已就绪」
cat > "$WORK/bin/stub-pull-image" <<'EOS2'
#!/usr/bin/env bash
exit 0
EOS2
chmod +x "$WORK/bin/stub-pull-image"

run_case() { # run_case <名字> <期望rc> <env...> -- <args...>
  name="$1"; want="$2"; shift 2
  envs=(); while [ "$1" != "--" ]; do envs+=("$1"); shift; done; shift
  set +e
  out="$(env CNB_TOKEN=x CNB_REPO_SLUG=liu/Repo CNB_API_ENDPOINT=http://127.0.0.1:1 \
    PATH="$WORK/bin:$PATH" RP_SELFTEST_STATE="$WORK/created" \
    RELEASE_PLUGIN_PULL_IMAGE=stub-pull-image "${envs[@]}" bash -c '
      . "$RP_PLUGIN_LIB"
      release_plugin_publish "$@"' _ "$@" 2>&1)"
  rc=$?
  set -e
  chk "$want" "$rc" "$name"
  printf '%s\n' "$out" | sed 's/^/      | /'
}

echo "=== 用例 1：首次发布，无可删附件（DELETE 报「附件不存在」→ 放过），上传+回读通过 ==="
rm -f "$WORK/created"
run_case "首次发布 rc=0" 0 FAKE_DELETE=absent FAKE_ASSETS=ok -- \
  --release-tag dev --repo liu/Repo --kind pre --make-latest false --delete-old 1 \
  --engine "$WORK/engine.sh" -- "$WORK/dist/A.txt" "$WORK/dist/B.txt"

echo "=== 用例 2：滚动覆盖，DELETE 失败但不是「不存在」→ 判红，不上传 ==="
run_case "删除失败 rc=1" 1 FAKE_DELETE=fail -- \
  --release-tag dev --kind pre --delete-old 1 --engine "$WORK/engine.sh" -- \
  "$WORK/dist/A.txt" "$WORK/dist/B.txt"

echo "=== 用例 3：上传失败 → 判红并点名「旧附件已被清」==="
run_case "上传失败 rc=1" 1 FAKE_DELETE=ok FAKE_UPLOAD=fail -- \
  --release-tag dev --kind pre --delete-old 1 --engine "$WORK/engine.sh" -- \
  "$WORK/dist/A.txt" "$WORK/dist/B.txt"

echo "=== 用例 4：上传退出码 0 但既没有收尾标记也没有「上传成功」行 → 判红（空跑）==="
cat > "$WORK/engine2.sh" <<'EOS2'
#!/usr/bin/env bash
case "$1" in
info|image) exit 0 ;;
run) echo "没有需要处理的附件"; exit 0 ;;
esac
EOS2
chmod +x "$WORK/engine2.sh"
run_case "空跑 rc=1" 1 FAKE_DELETE=ok -- \
  --release-tag dev --kind pre --delete-old 1 --engine "$WORK/engine2.sh" -- \
  "$WORK/dist/A.txt"

echo "=== 用例 5b：清单形态必须是「相对挂载点」的 dist/<名>（ISSUE #219 回归）==="
#  ⚠️ 这条专盯根因：插件把清单里的字符串当 glob 去比 displayPath，
#     而 displayPath 相对 cwd（= 挂载点 /work），所以必须带 `dist/` 这一层。
#     只给裸文件名的旧写法会让插件「检测到文件：[]」后退出码 0 空跑 ——
#     这里用 FAKE_STRICT 复现那种插件，清单形态不对就必须判红。
run_case "dist/<名> 形态通过 rc=0" 0 FAKE_DELETE=absent FAKE_STRICT=1 FAKE_ASSETS=ok -- \
  --release-tag dev --kind pre --delete-old 0 --engine "$WORK/engine.sh" -- \
  "$WORK/dist/A.txt" "$WORK/dist/B.txt" >"$WORK/case5b.log" 2>&1
case5b_rc=$?
#  ⚠️ 2026-10-28 翻车回归：清单必须**每个文件只有一条** `dist/<名>`。
#     曾经每文件给 `dist/<名>` + `./dist/<名>` 两条「兼容」，实机证明
#     micromatch 对两条都命中 —— 每个产物上传两遍。这里把单条形态钉死。
if grep -q '附件清单：\["dist/A.txt","dist/B.txt"\]' "$WORK/case5b.log" &&
	! grep -q '"\./dist/' "$WORK/case5b.log"; then
	printf '  ✅ 清单为单条 dist/<名> 形态，无 ./dist/ 双前缀\n'
else
	printf '  ❌ 清单形态不对（缺 dist/ 前缀或仍有 ./dist/ 双前缀 → 每文件会上传两遍）\n'
	grep '附件清单：' "$WORK/case5b.log" | sed 's/^/      | /'
	RC_ALL=1
fi

echo "=== 用例 5c：旧写法（裸文件名）就是插件认不出的形态 —— 反例钉住 ==="
#  这条不复现「插件空跑=0」，而是把判据钉在字符串上：
#  裸文件名 ≠ displayPath（displayPath 相对挂载点，永远带 dist/ 那一层）。
_list="$(bash -c '. "$RP_PLUGIN_LIB"; _rp_attach_list "$1"' _ "$WORK/dist/A.txt")"
case "$_list" in
'["dist/A.txt"]') printf '  ✅ 清单形态：%s\n' "$_list" ;;
*./dist*) printf '  ❌ 清单含 ./dist/ 双前缀（每文件会被上传两遍）：%s\n' "$_list"; RC_ALL=1 ;;
*"dist/A.txt"*) printf '  ❌ 清单形态不对（期望恰为 ["dist/A.txt"]）：%s\n' "$_list"; RC_ALL=1 ;;
esac

echo "=== 用例 5：回读校验发现附件没挂上 → 判红 ==="
rm -f "$WORK/created"
run_case "回读缺件 rc=1" 1 FAKE_DELETE=ok FAKE_ASSETS=empty -- \
  --release-tag dev --kind pre --delete-old 0 --engine "$WORK/engine.sh" -- \
  "$WORK/dist/A.txt" "$WORK/dist/B.txt"

echo "=== 用例 6：本地文件缺失 → 一开始就判红（不白跑一次删→建→传）==="
run_case "产物缺失 rc=1" 1 -- \
  --release-tag dev --engine "$WORK/engine.sh" -- "$WORK/dist/A.txt" "$WORK/dist/NOPE.txt"

echo "=== 用例 7：没有引擎 → 判红 ==="
run_case "无引擎 rc=1" 1 -- \
  --release-tag dev --engine "/nonexistent/docker" -- "$WORK/dist/A.txt"

echo "=== 用例 9：版本已存在，--verbose 的 JSON 里要能抠出版本 id（ISSUE #217 回归）==="
#  这条专盯「id 抠不出来 → 上传 stage 判红」：假 CLI 对 --verbose 打 JSON
#  （与真实 cnb CLI 一致），资产数组里也有一个 id，抠错就会拿到附件 id 或空串。
run_case "已存在取 id rc=0" 0 FAKE_DELETE=absent FAKE_ASSETS=ok -- \
  --release-tag dev --kind pre --delete-old 0 --engine "$WORK/engine.sh" -- \
  "$WORK/dist/A.txt" "$WORK/dist/B.txt" >"$WORK/case9.log" 2>&1
case9_rc=$?
if grep -q 'Release dev 已存在（id=42）' "$WORK/case9.log"; then
	printf '  ✅ 从 JSON 渲染取到版本 id=42（不是附件 id、不是空串）\n'
else
	printf '  ❌ 没从 JSON 渲染里取到版本 id —— 上传会在「拿不到 Release id」处判红\n'
	sed 's/^/      | /' "$WORK/case9.log"
	RC_ALL=1
fi

echo "=== 用例 8：缺 --release-tag → 参数错误 rc=2 ==="
run_case "缺参数 rc=2" 2 -- --engine "$WORK/engine.sh" -- "$WORK/dist/A.txt"

exit "$RC_ALL"

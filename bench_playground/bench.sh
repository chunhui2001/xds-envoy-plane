#!/usr/bin/env bash
# 交互式启动 Envoy 数据面压测：前置检查 → 确认必填项 → 回填 README01.md → 按档位开打。
set -u

ROOT="$(cd "$(dirname "$0")" && pwd)"
README="$ROOT/README01.md"
HW_URL="${HW_URL:-http://127.0.0.1:11111/hw}"
COMPOSE="${COMPOSE:-/Users/keesh/workspace/docker-image/debian13/debian13.envoy-1.39.1/docker-compose.yml}"
PROBE_TXT="$ROOT/.probe_hw.last.txt"
FILL_START="<!-- BENCH_FILL:START -->"
FILL_END="<!-- BENCH_FILL:END -->"

say() { printf '%s\n' "$*"; }
hr() { say "----------------------------------------"; }

prompt_out() { printf "$@" >&2; }

prompt_in() {
	# prompt_in VAR
	local _ans=""
	IFS= read -r _ans || true
	printf -v "$1" '%s' "$_ans"
}

ask() {
	# ask VAR "prompt" "default"
	local var="$1" prompt="$2" def="${3:-}" ans=""
	if [ -n "$def" ]; then
		prompt_out '%s [%s]: ' "$prompt" "$def"
	else
		prompt_out '%s: ' "$prompt"
	fi
	prompt_in ans
	if [ -z "$ans" ]; then
		ans="$def"
	fi
	printf -v "$var" '%s' "$ans"
}

yesno() {
	# yesno VAR "prompt" "Y|N"
	local var="$1" prompt="$2" def="${3:-Y}" ans=""
	prompt_out '%s [%s]: ' "$prompt" "$def"
	prompt_in ans
	ans="$(printf '%s' "${ans:-$def}" | tr '[:upper:]' '[:lower:]')"
	case "$ans" in
	y | yes | 是) printf -v "$var" 'yes' ;;
	*) printf -v "$var" 'no' ;;
	esac
}

choose() {
	# choose VAR "prompt" "a|b|c" "default"
	local var="$1" prompt="$2" opts="$3" def="${4:-}" ans=""
	prompt_out '%s (%s) [%s]: ' "$prompt" "$opts" "$def"
	prompt_in ans
	ans="${ans:-$def}"
	printf -v "$var" '%s' "$ans"
}

probe_kv() {
	# 只读实测段，跳过开头「字段说明」里同名的键。
	awk -v k="$1" '
		$0 ~ /^=== envoy bench hardware probe ===/ { go = 1; next }
		go && $1 == k { $1 = ""; sub(/^[[:space:]]+/, ""); print; exit }
	' "$PROBE_TXT" 2>/dev/null || true
}

read_filled() {
	# read_filled KEY → 已回填表里的值（没有则空）
	awk -F'|' -v k="$1" '
		$0 ~ /BENCH_FILL:END/ { exit }
		seen && NF >= 3 {
			key = $2; gsub(/^[[:space:]]+|[[:space:]]+$/, "", key)
			val = $3; gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
			gsub(/`/, "", val)
			if (key == k) { print val; exit }
		}
		$0 ~ /BENCH_FILL:START/ { seen = 1 }
	' "$README" 2>/dev/null || true
}

fetch_hw() {
	say ""
	say "== 前置：硬件探测 =="
	say "GET $HW_URL"
	if curl -fsS --max-time 8 "$HW_URL" >"$PROBE_TXT" 2>/tmp/bench_hw.err; then
		say "探测成功。"
		return 0
	fi
	say "探测失败：$(tr '\n' ' ' </tmp/bench_hw.err)"
	yesno DO_UP "是否用 docker-compose 拉起目标容器" "Y"
	if [ "$DO_UP" = "yes" ] && [ -f "$COMPOSE" ]; then
		(cd "$(dirname "$COMPOSE")" && docker-compose -f "$COMPOSE" up -d)
		say "等待 hwprobe 起来…"
		i=0
		while [ "$i" -lt 20 ]; do
			if curl -fsS --max-time 3 "$HW_URL" >"$PROBE_TXT" 2>/dev/null; then
				say "探测成功。"
				return 0
			fi
			i=$((i + 1))
			sleep 1
		done
	fi
	yesno DO_LOCAL "改为本机跑 probe_hw.sh" "Y"
	if [ "$DO_LOCAL" = "yes" ]; then
		local sh=""
		for cand in \
			"$ROOT/probe_hw.sh" \
			"/Users/keesh/workspace/docker-image/debian13/debian13.envoy-1.39.1/hwprobe/probe_hw.sh"; do
			[ -f "$cand" ] && sh="$cand" && break
		done
		if [ -z "$sh" ]; then
			say "找不到 probe_hw.sh"
			return 1
		fi
		bash "$sh" | tee "$PROBE_TXT"
		return 0
	fi
	return 1
}

summarize_probe() {
	TIER="$(probe_kv suggested_tier)"
	CPU_THREADS="$(probe_kv cpu_threads)"
	CPU_MODEL="$(probe_kv cpu_model)"
	MEM_TOTAL="$(probe_kv mem_total)"
	GOV="$(probe_kv cpu_governor)"
	ULIMIT_N="$(probe_kv ulimit_nofile)"
	SOMAXCONN="$(probe_kv somaxconn)"
	PROBE_OS="$(probe_kv os)"
	PROBE_HOST="$(probe_kv host)"
	ENVOY_PIDS="$(probe_kv pids)"
	ENVOY_CMD="$(probe_kv cmdline)"
	CONCURRENCY="$(printf '%s' "$ENVOY_CMD" | sed -n 's/.*--concurrency[= ]\([0-9][0-9]*\).*/\1/p' | head -n1)"

	say ""
	say "== 探测摘要 =="
	printf '  %-18s %s\n' host "$PROBE_HOST"
	printf '  %-18s %s\n' os "$PROBE_OS"
	printf '  %-18s %s\n' cpu_model "$CPU_MODEL"
	printf '  %-18s %s\n' cpu_threads "$CPU_THREADS"
	printf '  %-18s %s\n' mem_total "$MEM_TOTAL"
	printf '  %-18s %s\n' cpu_governor "$GOV"
	printf '  %-18s %s\n' ulimit_nofile "$ULIMIT_N"
	printf '  %-18s %s\n' somaxconn "$SOMAXCONN"
	printf '  %-18s %s\n' envoy_pids "${ENVOY_PIDS:-not running}"
	printf '  %-18s %s\n' concurrency "${CONCURRENCY:-（cmdline 里没有 --concurrency）}"
	printf '  %-18s %s\n' suggested_tier "$TIER"

	WARNINGS=""
	if [ "$GOV" = "powersave" ]; then
		WARNINGS="${WARNINGS}- cpu_governor=powersave，峰值 RPS 会被压低。"$'\n'
	fi
	case "$ULIMIT_N" in
	'' | n/a | unknown) ;;
	*[!0-9]*) ;;
	*)
		if [ "$ULIMIT_N" -lt 4096 ]; then
			WARNINGS="${WARNINGS}- ulimit_nofile=${ULIMIT_N} 偏低，高并发容易 EMFILE。"$'\n'
		fi
		;;
	esac
	if [ "${ENVOY_PIDS:-not running}" = "not running" ]; then
		WARNINGS="${WARNINGS}- 探测机上看不到 envoy 进程（容器内探测才能看到容器里的 envoy）。"$'\n'
	fi
	if [ -n "$WARNINGS" ]; then
		say ""
		say "前置警告："
		printf '%s' "$WARNINGS"
	fi
}

check_local_tools() {
	say ""
	say "== 前置：本机压测工具 =="
	HAVE_HEY=no
	HAVE_WRK=no
	HAVE_H2LOAD=no
	HAVE_VEGETA=no
	command -v hey >/dev/null 2>&1 && HAVE_HEY=yes
	command -v wrk >/dev/null 2>&1 && HAVE_WRK=yes
	command -v h2load >/dev/null 2>&1 && HAVE_H2LOAD=yes
	command -v vegeta >/dev/null 2>&1 && HAVE_VEGETA=yes
	printf '  hey      %s\n' "$HAVE_HEY"
	printf '  wrk      %s\n' "$HAVE_WRK"
	printf '  h2load   %s\n' "$HAVE_H2LOAD"
	printf '  vegeta   %s\n' "$HAVE_VEGETA"
	printf '  curl     %s\n' "$(command -v curl >/dev/null 2>&1 && echo yes || echo no)"
	if [ "$HAVE_HEY" != "yes" ] && [ "$HAVE_WRK" != "yes" ]; then
		say "hey / wrk 都没有，后面只能生成命令，不能在本机开打。"
	fi
}

collect_answers() {
	say ""
	say "== 需要确认的项（回车用默认） =="

	local d_client d_listener d_host d_how d_conc d_net d_prod d_os
	d_client="$(read_filled '压测客户端')"
	d_listener="$(read_filled '目标 listener')"
	d_host="$(read_filled 'Host / SNI')"
	d_how="$(read_filled 'Envoy 怎么起的')"
	d_conc="$(read_filled '--concurrency')"
	d_net="$(read_filled '万兆 / 同机房')"
	d_prod="$(read_filled '是否打生产 listener')"
	d_os="$(read_filled '目标 OS')"

	[ -z "$d_client" ] && d_client="同机"
	[ -z "$d_listener" ] && d_listener="http://127.0.0.1:19933"
	[ "$d_host" = "（无）" ] && d_host=""
	[ -z "$d_how" ] && d_how="Docker"
	[ -z "$d_conc" ] && d_conc="${CONCURRENCY:-4}"
	[ -z "$d_net" ] && d_net="同机，不适用"
	[ -z "$d_prod" ] && d_prod="否，只打 DirectResponse /benchmark"
	[ -z "$d_os" ] && d_os="${PROBE_OS:-Darwin}"

	choose CLIENT "压测客户端在哪" "同机|另一台" "$d_client"
	ask LISTENER "要打的 listener（协议+IP:端口）" "$d_listener"
	ask HOST_SNI "可选 Host / SNI（没有就回车）" "$d_host"
	choose HOW "Envoy 怎么起的" "本机进程|Docker|systemd" "$d_how"
	ask CONC "--concurrency（不知道就用探测值）" "$d_conc"
	ask NET "压测机和目标机是否万兆/同机房" "$d_net"
	choose PROD "这一阶段是否打生产 listener（Lua/Authz/RLS）" "否|是" "$d_prod"
	choose TARGET_OS "目标 OS" "Linux|Darwin" "$d_os"

	if [ "$TIER" = "large" ] && [ "$CLIENT" = "同机" ]; then
		say "档位 large 文档要求独立压测机。同机数字会严重偏悲观。"
		yesno KEEP_SAME "仍按同机继续" "N"
		if [ "$KEEP_SAME" != "yes" ]; then
			CLIENT="另一台"
		fi
	fi
	if printf '%s' "$PROD" | grep -q '^是'; then
		say "生产 listener 会把 Lua/Authz/RLS 算进数字，不是数据面基线。"
		yesno KEEP_PROD "确认仍要打生产 listener" "N"
		if [ "$KEEP_PROD" != "yes" ]; then
			PROD="否，只打 DirectResponse /benchmark"
		fi
	fi

	BENCH_URL="${LISTENER%/}/benchmark"
	INFO_URL="${LISTENER%/}/info"
}

preflight_info() {
	say ""
	say "== 前置：curl /info =="
	say "GET $INFO_URL"
	local extra=()
	if [ -n "$HOST_SNI" ]; then
		extra=(-H "Host: $HOST_SNI")
	fi
	if curl -kfsS --max-time 8 "${extra[@]}" "$INFO_URL" >/tmp/bench_info.out 2>/tmp/bench_info.err; then
		say "listener 存活：$(tr '\n' ' ' </tmp/bench_info.out)"
		INFO_OK=yes
		return 0
	fi
	say " /info 失败：$(tr '\n' ' ' </tmp/bench_info.err)"
	INFO_OK=no
	yesno CONT "listener 未确认，仍继续写文档 / 生成命令" "N"
	if [ "$CONT" != "yes" ]; then
		return 1
	fi
	return 0
}

build_plan() {
	HEY_CS=""
	WRK_T=""
	WRK_CS=""
	H2_N=""
	H2_C=""
	case "$TIER" in
	large)
		HEY_CS="256 512 1024"
		WRK_T=8
		WRK_CS="512 1024"
		H2_N=500000
		H2_C=256
		;;
	small)
		HEY_CS="16 32 64"
		WRK_T=2
		WRK_CS="64"
		H2_N=100000
		H2_C=32
		;;
	*)
		TIER="${TIER:-medium}"
		HEY_CS="32 64 128 256"
		WRK_T=4
		WRK_CS="128 256"
		H2_N=100000
		H2_C=64
		;;
	esac

	HEY_HOST=""
	WRK_HOST=""
	if [ -n "$HOST_SNI" ]; then
		HEY_HOST="-host $HOST_SNI"
		WRK_HOST="-H \"Host: $HOST_SNI\""
	fi

	PLAN_MD=""
	PLAN_MD+="- 档位：\`${TIER}\`（cpu_threads=${CPU_THREADS:-?}）"$'\n'
	PLAN_MD+="- 先 \`curl\` \`/info\`，再打 \`/benchmark\`；每次 30s；错误率应接近 0。"$'\n'
	if [ "$CLIENT" = "同机" ]; then
		PLAN_MD+="- 同机：数字偏悲观。Linux 用 \`taskset\` 把 hey/wrk 和 Envoy 绑到不同核。"$'\n'
	fi
	PLAN_MD+=$'\n'
	local c
	for c in $HEY_CS; do
		PLAN_MD+="\`\`\`"$'\n'
		PLAN_MD+="hey -z 30s -c $c $HEY_HOST $BENCH_URL"$'\n'
		PLAN_MD+="\`\`\`"$'\n'
	done
	for c in $WRK_CS; do
		PLAN_MD+="\`\`\`"$'\n'
		PLAN_MD+="wrk -t${WRK_T} -c${c} -d30s --latency $WRK_HOST $BENCH_URL"$'\n'
		PLAN_MD+="\`\`\`"$'\n'
	done
	if printf '%s' "$LISTENER" | grep -q '^https://'; then
		PLAN_MD+="\`\`\`"$'\n'
		PLAN_MD+="h2load -n${H2_N} -c${H2_C} --h1 $BENCH_URL"$'\n'
		PLAN_MD+="h2load -n${H2_N} -c${H2_C} $BENCH_URL"$'\n'
		PLAN_MD+="\`\`\`"$'\n'
	fi
}

write_readme() {
	local now host_cell
	now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
	host_cell="${HOST_SNI:-（无）}"
	local body
	body=$(
		cat <<EOF
## 已回填的压测参数

> 由 \`bench.sh\` 于 ${now} 写入。再跑脚本会覆盖本段。

| 项 | 值 |
| --- | --- |
| 压测客户端 | ${CLIENT} |
| 目标 listener | \`${LISTENER}\` |
| Host / SNI | ${host_cell} |
| Envoy 怎么起的 | ${HOW} |
| --concurrency | ${CONC} |
| 万兆 / 同机房 | ${NET} |
| 是否打生产 listener | ${PROD} |
| 目标 OS | ${TARGET_OS} |
| suggested_tier | ${TIER}（cpu_threads=${CPU_THREADS:-?}） |
| 硬件探测 | \`${HW_URL}\` |
| /info | ${INFO_OK} |
| 探测 host | ${PROBE_HOST:-} |

### 本档位具体命令

${PLAN_MD}
EOF
	)

	BODY_FILE="$(mktemp)"
	printf '%s\n' "$body" >"$BODY_FILE"
	python3 - "$README" "$BODY_FILE" "$FILL_START" "$FILL_END" <<'PY'
import pathlib, sys
readme, body_path, start, end = sys.argv[1:5]
text = pathlib.Path(readme).read_text()
body = pathlib.Path(body_path).read_text().rstrip() + "\n"
block = f"{start}\n{body}{end}\n"
if start in text and end in text:
    pre, rest = text.split(start, 1)
    _, post = rest.split(end, 1)
    text = pre + block + post.lstrip("\n")
    if not text.endswith("\n"):
        text += "\n"
else:
    if not text.endswith("\n"):
        text += "\n"
    text += "\n" + block
pathlib.Path(readme).write_text(text)
PY
	rm -f "$BODY_FILE"
	say ""
	say "已回填 $README"
}

show_plan() {
	say ""
	say "== 本档位命令 =="
	printf '%s' "$PLAN_MD" | sed 's/^# //'
}

run_one() {
	local title="$1"
	shift
	say ""
	hr
	say "跑：$title"
	say "$*"
	hr
	# shellcheck disable=SC2086
	eval "$@"
}

run_plan() {
	say ""
	choose RUN "现在开打？" "跳过|hey|wrk|全部" "跳过"
	if [ "$RUN" = "跳过" ]; then
		say "只写了文档，没有打。"
		return 0
	fi
	if [ "$INFO_OK" != "yes" ]; then
		say "/info 没过，不打。"
		return 1
	fi
	local outdir c
	outdir="$ROOT/results/$(date +%Y%m%dT%H%M%S)"
	mkdir -p "$outdir"
	if [ "$RUN" = "hey" ] || [ "$RUN" = "全部" ]; then
		if [ "$HAVE_HEY" != "yes" ]; then
			say "本机没有 hey，跳过。"
		else
			for c in $HEY_CS; do
				run_one "hey -c $c" hey -z 30s -c "$c" $HEY_HOST "$BENCH_URL" | tee "$outdir/hey-c${c}.txt"
			done
		fi
	fi
	if [ "$RUN" = "wrk" ] || [ "$RUN" = "全部" ]; then
		if [ "$HAVE_WRK" != "yes" ]; then
			say "本机没有 wrk，跳过。"
		else
			for c in $WRK_CS; do
				if [ -n "$HOST_SNI" ]; then
					run_one "wrk -c $c" wrk -t"$WRK_T" -c "$c" -d30s --latency -H "Host: $HOST_SNI" "$BENCH_URL" | tee "$outdir/wrk-c${c}.txt"
				else
					run_one "wrk -c $c" wrk -t"$WRK_T" -c "$c" -d30s --latency "$BENCH_URL" | tee "$outdir/wrk-c${c}.txt"
				fi
			done
		fi
	fi
	say ""
	say "原始输出在 $outdir"
}

main() {
	say "Envoy 数据面压测（只打 /benchmark DirectResponse，不打控制面、不打上游）"
	hr
	fetch_hw || { say "没有硬件探测，不能出档位。"; exit 1; }
	summarize_probe
	check_local_tools
	collect_answers
	preflight_info || exit 1
	build_plan
	say ""
	say "== 将写入文档 =="
	printf '  客户端=%s  listener=%s  Host=%s\n' "$CLIENT" "$LISTENER" "${HOST_SNI:-（无）}"
	printf '  启动=%s  concurrency=%s  档位=%s\n' "$HOW" "$CONC" "$TIER"
	printf '  生产 listener=%s  网络=%s  OS=%s\n' "$PROD" "$NET" "$TARGET_OS"
	yesno DO_WRITE "回填到 README01.md" "Y"
	if [ "$DO_WRITE" = "yes" ]; then
		write_readme
	fi
	show_plan
	run_plan
}

main "$@"

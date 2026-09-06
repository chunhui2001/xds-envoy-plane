#!/usr/bin/env bash
# 检测 go.mod 依赖的最新版本（含不兼容主版本）。只读，不改 go.mod。
# 用法: ./check-deps.sh
#       make check-deps
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

if [[ ! -f go.mod ]]; then
  echo "error: go.mod not found in $ROOT" >&2
  exit 1
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "error: python3 is required" >&2
  exit 1
fi

GOPROXY_VAL="${GOPROXY:-$(go env GOPROXY 2>/dev/null || true)}"
export GOPROXY_VAL

python3 - <<'PY'
import json, os, re, subprocess, sys, concurrent.futures

GOPROXY = os.environ.get("GOPROXY_VAL") or "https://goproxy.cn,direct"
candidates = []
for p in GOPROXY.split(","):
    p = p.strip()
    if p and p not in ("direct", "off") and p.startswith("http"):
        candidates.append(p.rstrip("/"))
if not candidates:
    candidates = ["https://goproxy.cn", "https://goproxy.io"]


def proxy_ok(base):
    url = f"{base}/github.com/gin-gonic/gin/@latest"
    r = subprocess.run(
        ["curl", "-fsS", "--max-time", "4", "-A", "check-deps/1.0", url],
        capture_output=True, text=True,
    )
    return r.returncode == 0


# curl 走 HTTP 代理时，goproxy.io 常被 Cloudflare 拦截；优先用能通的那一个。
ordered = []
for p in candidates:
    if "goproxy.cn" in p:
        ordered.insert(0, p)
    else:
        ordered.append(p)

proxies = []
for p in ordered:
    if proxy_ok(p):
        proxies = [p]
        break
if not proxies:
    proxies = ordered[:1]


def encode_mod(path):
    return "".join("!" + c.lower() if c.isupper() else c for c in path)


def curl_latest(path):
    last_err = None
    for base in proxies:
        url = f"{base}/{encode_mod(path)}/@latest"
        r = subprocess.run(
            ["curl", "-fsS", "--max-time", "8", "-A", "check-deps/1.0", url],
            capture_output=True, text=True,
        )
        if r.returncode == 0:
            try:
                return json.loads(r.stdout).get("Version")
            except Exception as e:
                last_err = e
                continue
        last_err = r.stderr.strip() or f"curl exit {r.returncode}"
    return None


def parse_gomod(text):
    reqs = []
    in_require = False
    for line in text.splitlines():
        s = line.strip()
        if s.startswith("require ("):
            in_require = True
            continue
        if in_require and s == ")":
            in_require = False
            continue
        m = re.match(r"^(\S+)\s+(\S+)", s)
        if not in_require or not m:
            continue
        path, ver = m.group(1), m.group(2)
        if not ver.startswith("v"):
            continue
        reqs.append((path, ver, "// indirect" in s))
    return reqs


def base_path(path):
    m = re.search(r"/v(\d+)$", path)
    if m:
        return path[: m.start()], int(m.group(1)), "slash"
    m = re.search(r"\.v(\d+)$", path)
    if m:
        return path[: m.start()], int(m.group(1)), "gopkg"
    return path, None, "none"


def ver_tuple(v):
    raw = v[1:] if v.startswith("v") else v
    pre = 0 if ("-" in raw or "+" in raw) else 1
    core = re.split(r"[-+]", raw, maxsplit=1)[0]
    parts = []
    for p in core.split("."):
        try:
            parts.append(int(p))
        except ValueError:
            parts.append(0)
    while len(parts) < 3:
        parts.append(0)
    return (parts[0], parts[1], parts[2], pre)


def is_newer(latest, current):
    if not latest or latest == current:
        return False
    try:
        return ver_tuple(latest) > ver_tuple(current)
    except Exception:
        return latest != current


def infer_major(path, ver):
    _, major, _ = base_path(path)
    if major is not None:
        return major
    mv = ver[1:].split(".")[0] if ver.startswith("v") else "0"
    return int(mv) if mv.isdigit() else 0


def probe_incompat(path, ver):
    base, major, kind = base_path(path)
    if major is None:
        major = infer_major(path, ver)
    found, misses = [], 0
    probe_from = max(major + 1, 2)
    for maj in range(probe_from, probe_from + 4):
        cand = f"{base}.v{maj}" if kind == "gopkg" else f"{base}/v{maj}"
        latest = curl_latest(cand)
        if latest:
            found.append((cand, latest))
            misses = 0
        else:
            misses += 1
            if misses >= 2:
                break
    return found


def work(item):
    path, ver, indirect = item
    return {
        "path": path,
        "current": ver,
        "latest_same": curl_latest(path),
        "incompat": probe_incompat(path, ver),
        "indirect": indirect,
    }


reqs = parse_gomod(open("go.mod").read())
rows = []
with concurrent.futures.ThreadPoolExecutor(max_workers=12) as ex:
    for row in ex.map(work, reqs):
        rows.append(row)

direct = [r for r in rows if not r["indirect"]]
indirect = [r for r in rows if r["indirect"]]

compat_updates = []
incompat_updates = []
pseudo_ahead = []

for r in rows:
    latest = r["latest_same"]
    if is_newer(latest, r["current"]):
        compat_updates.append(r)
    elif latest and latest != r["current"] and not is_newer(latest, r["current"]):
        pseudo_ahead.append(r)
    if r["incompat"]:
        incompat_updates.append(r)


def print_table(title, items, kind):
    print(title)
    if not items:
        print("  (无)")
        print()
        return
    for r in items:
        extra = ""
        if kind == "compat":
            extra = f"  ->  {r['latest_same']}"
        elif kind == "incompat":
            extra = "  ->  " + ", ".join(f"{p}@{v}" for p, v in r["incompat"])
        elif kind == "pseudo":
            extra = f"  tag={r['latest_same']} (当前是更新的 pseudo-version)"
        flag = "indirect" if r["indirect"] else "direct  "
        print(f"  [{flag}] {r['path']}  {r['current']}{extra}")
    print()


print(f"proxy: {', '.join(proxies)}")
print(f"modules in go.mod: {len(rows)} (direct {len(direct)}, indirect {len(indirect)})")
print()
print_table("== 同主版本可升级 ==", compat_updates, "compat")
print_table("== 不兼容主版本（需改 import path）==", incompat_updates, "incompat")
print_table("== 当前 pseudo-version 新于最新 tag（不必回退）==", pseudo_ahead, "pseudo")

if not compat_updates and not incompat_updates:
    print("全部同主版本已是最新。")
if incompat_updates:
    print("不兼容升级不会被 go get -u 自动执行，需要改模块路径后再 go get。")
PY

#!/usr/bin/env bash
# 本地构建并上传 Veda 安装包、更新归档、增量与更新清单到 GitHub draft release。
#
# 用法:
#   scripts/release.sh [all|macos|windows]
#
# 更新签名私钥默认读取 ~/.config/veda-signing/mygo-update.key，
# 也可用环境变量 MYGO_UPDATER_PRIVATE_KEY 覆盖（私钥切勿提交到仓库）。
#
# 前置条件:
#   - 当前在 main 分支，版本号已写入 mygo.json 与 CHANGELOG.md 对应段落
#   - 版本号对应的附注 tag 已推送，且指向当前 HEAD
#   - 本机存在更新签名私钥文件或已设置 MYGO_UPDATER_PRIVATE_KEY
#   - 已安装 gh 并登录（gh auth login），Go 1.27.3+；macOS 上编译 Windows 安装包需要 makensis
set -euo pipefail

cd "$(dirname "$0")/.."

target="${1:-all}"
case "$target" in
  all|macos|windows) ;;
  *) echo "用法: $0 [all|macos|windows]" >&2; exit 1 ;;
esac

key_file="${HOME}/.config/veda-signing/mygo-update.key"
if [[ -z "${MYGO_UPDATER_PRIVATE_KEY:-}" ]]; then
  if [[ -r "$key_file" ]]; then
    MYGO_UPDATER_PRIVATE_KEY="$(cat "$key_file")"
  else
    echo "找不到更新签名私钥 $key_file，也没有设置 MYGO_UPDATER_PRIVATE_KEY" >&2
    exit 1
  fi
fi
export MYGO_UPDATER_PRIVATE_KEY

if [[ "$(git rev-parse --abbrev-ref HEAD)" != "main" ]]; then
  echo "只能在 main 分支发布，当前为 $(git rev-parse --abbrev-ref HEAD)" >&2
  exit 1
fi

if [[ -n "$(git status --porcelain --untracked-files=no)" ]]; then
  echo "工作区有未提交改动，请先提交或清理" >&2
  exit 1
fi

version="$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]+)".*/\1/p' mygo.json | head -1)"
tag="v${version}"
if [[ -z "$version" ]]; then
  echo "无法从 mygo.json 读取版本号" >&2
  exit 1
fi

if ! grep -qE "^## ${version}$" CHANGELOG.md; then
  echo "CHANGELOG.md 缺少 ## ${version} 段落" >&2
  exit 1
fi

git fetch --tags origin
if [[ "$(git rev-parse -q --verify "refs/tags/${tag}^{commit}" || true)" != "$(git rev-parse HEAD)" ]]; then
  echo "tag ${tag} 不存在或没有指向当前 HEAD，请先在 main 上打并推送附注 tag" >&2
  exit 1
fi
if ! git ls-remote --exit-code --tags origin "refs/tags/${tag}" >/dev/null 2>&1; then
  echo "远端缺少 tag ${tag}，请先执行 git push origin ${tag}" >&2
  exit 1
fi

go test ./...
go vet ./...
go tool mygo vet

if [[ "$target" == "all" || "$target" == "macos" ]]; then
  go tool mygo build -platform "darwin/arm64,darwin/amd64" -upload
fi
if [[ "$target" == "all" || "$target" == "windows" ]]; then
  go tool mygo build -platform "windows/amd64" -upload
fi

echo
echo "已上传到 draft release ${tag}。写好更新日志并确认资产齐全后发布："
echo "  gh release edit ${tag} --notes-file .task/release-notes-${tag}.md"
echo "  gh release edit ${tag} --draft=false"

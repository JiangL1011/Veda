---
name: veda-release
description: 发布 Veda 新版本：同步版本号、提交并推送附注 tag、本地编译并上传各平台产物到 GitHub Release、写入三段式更新日志。当用户要求发版、发布新版本、推送 tag、写 release notes 时使用。
whenToUse: 用户说「发布 X.Y.Z」「发个版」「提交并推送一个 tag」「在 release 页面写更新日志」，或需要为已有 tag 补写 Release 正文 / 上传产物时。
---

# Veda 发版流程（MyGo）

仓库（`JiangL1011/Veda`）使用 MyGo 原生 UI 与签名更新。发布**不使用 GitHub Actions**，流程为：**定版本号 → 同步 `mygo.json` 与 `CHANGELOG.md` → 提交推送 main → 打并推送附注 tag → 本地编译并上传 → 发布 Release 并写更新日志**。安装包、更新归档、增量与 `update-<platform>.json` 清单由本地 `go tool mygo build -upload`（或 `scripts/release.sh`）生成并通过 `gh` CLI 上传到 draft release。

## 前置检查

```bash
git status --short
git fetch origin && git log --oneline -1 origin/main
gh auth status
gh api repos/JiangL1011/Veda --jq .permissions   # 需要 push 或 admin 为 true
go version                                        # 需要 1.27.3+
which makensis                                    # macOS 编译 Windows 安装包需要 NSIS；缺失时 brew install makensis
ls -l ~/.config/veda-signing/mygo-update.key      # 更新签名私钥（本地保管，不进仓库）
go test ./... && go vet ./... && go tool mygo vet
```

- `gh` 账号必须有写权限，否则上传与 `gh release edit` 会失败。
- 更新签名私钥由维护者本地保管在 `~/.config/veda-signing/mygo-update.key`（对应 `mygo.json` 的 `updates.publicKey`）；`scripts/release.sh` 会自动读取该文件，也可用环境变量 `MYGO_UPDATER_PRIVATE_KEY` 覆盖。私钥丢失会导致已安装用户无法更新，任何情况下不要提交私钥到仓库，也不要写入 `mygo.json` 的 `updates.privateKey`。
- 本机编译需要 macOS（`darwin/arm64,darwin/amd64`）与 Windows（`windows/amd64`）全部由本地交叉构建；macOS 上安装 `makensis` 即可生成 Windows 安装包。
- 网络偶发失败时对 `git push` / `gh` 套重试循环。

## 第 1 步：确定版本号

```bash
git tag --list 'v*' --sort=-v:refname | head -1
git log --oneline v<PREV>..HEAD
```

- 用户提供版本号 → 直接用。
- 用户未提供 → 按提交类型推断（`feat` 升次版本、`fix` 等升修订号、破坏性变更升主版本），在动文件前先告诉用户并等待确认。

## 第 2 步：同步版本号与更新日志

```bash
NEW=0.3.0
# 唯一版本号来源（应用内版本、更新清单与安装包版本都从这里读取）
perl -0pi -e 's/("version":\s*")[^"]*(")/${1}'"$NEW"'${2}/' mygo.json
grep -n '"version"' mygo.json
```

- 在 `CHANGELOG.md` 顶部添加 `## $NEW` 段落（`mygo build` 会把它写入更新清单与更新窗口）。没有该段落时 `mygo build` 会失败。

## 第 3 步：提交并推送到 main

```bash
git add mygo.json CHANGELOG.md
git commit -m "chore(release): 版本号提升到 0.3.0"
git push origin main
```

## 第 4 步：打 tag 并推送

```bash
git tag -a v0.3.0 -m "Veda 0.3.0" -m "<一两句本版要点>"
git push origin v0.3.0
```

- 必须是附注 tag（`-a`），带 `v` 前缀；应用内版本号不带 `v`。
- tag 必须指向 `main` 上刚提交的版本号提交；`scripts/release.sh` 会校验 tag 已推送且指向当前 HEAD。

## 第 5 步：本地编译并上传到 draft release

```bash
# 一次构建并上传 macOS + Windows（推荐，自动读取 ~/.config/veda-signing/mygo-update.key）
scripts/release.sh

# 或用环境变量指定私钥，再分平台执行
export MYGO_UPDATER_PRIVATE_KEY="$(cat ~/.config/veda-signing/mygo-update.key)"
go tool mygo build -platform "darwin/arm64,darwin/amd64" -upload
go tool mygo build -platform "windows/amd64" -upload
```

- 每次 `-upload` 会创建或复用 `v<version>` 的 draft release，上传安装包、归档、增量、`SHA256SUMS` 与 `update-<platform>.json` 清单（清单最后上传，并合并其他平台已上传的校验和）。
- 任一平台失败先报给用户；注意检查私钥是否设置、`gh auth status`、macOS 签名（`macos.signingIdentity` 未配置时为 ad-hoc 签名）与 `makensis` 是否可用。
- 若只需补传某个平台（例如之前只上传了 Windows），执行对应的单平台命令即可。

## 第 6 步：发布 Release 并写更新日志

草稿写到 `.task/release-notes-vX.Y.Z.md`（`.task/` 已在 gitignore 中）。

格式固定：

- 三段标题：`## ✨ 新特性`、`## 🔧 优化`、`## 🐛 修复`。
- 每项一句话，不罗列实现细节；没有内容的段落整段删掉。
- 内容从两次 tag 之间提交总结；`feat` → 新特性，体验调整/精简/文案 → 优化，`fix` → 修复。

```bash
gh release edit v0.3.0 --notes-file .task/release-notes-vX.Y.Z.md
gh release edit v0.3.0 --draft=false
gh release view v0.3.0 --json tagName,isDraft,assets -q '.tagName, .isDraft, (.assets[].name)'
gh release view v0.3.0 --json body -q .body
```

- 确认 draft release 已发布（`isDraft=false`），且各平台安装包、归档、增量与 `update-<platform>.json` 清单已上传（macOS：`.dmg`、`.tar.gz`、`.delta`、`update-darwin-*.json`、`install.sh`；Windows：`-setup-*.exe`、`.tar.gz`、`.delta`、`update-windows-amd64.json`、`install.ps1`）。
- 更新说明的中文 `CHANGELOG.md` 段落也会进入更新清单；保持一致。

## 收尾

- 向用户报告：commit、tag、本地构建上传结果、Release 链接与本版更新日志。
- 清理临时文件，保持工作区干净。

## 检查清单

- [ ] `gh` 当前账号有 push/admin 权限
- [ ] 本机存在 `~/.config/veda-signing/mygo-update.key`（已设置 `MYGO_UPDATER_PRIVATE_KEY` 亦可，未提交到仓库）
- [ ] 版本号来自用户或已获确认
- [ ] `mygo.json` 与 `CHANGELOG.md` 同步完成
- [ ] main 与附注 tag 已推送，tag 指向当前 HEAD
- [ ] 本地 macOS 与 Windows 构建成功并上传到 draft release
- [ ] Release 已发布（`isDraft=false`）且各平台资产齐全
- [ ] Release 正文为三段式、每项一句话、无空标题
- [ ] 工作区干净，临时文件已清理

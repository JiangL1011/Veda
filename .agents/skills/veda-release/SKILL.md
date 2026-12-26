---
name: veda-release
description: 发布 Veda 新版本：同步版本号、提交并推送附注 tag、等 CI 构建、在 GitHub Release 页面写入三段式更新日志。当用户要求发版、发布新版本、推送 tag、写 release notes 时使用。
whenToUse: 用户说「发布 X.Y.Z」「发个版」「提交并推送一个 tag」「在 release 页面写更新日志」，或需要为已有 tag 补写 Release 正文时。
---

# Veda 发版流程（MyGo）

仓库（`JiangL1011/Veda`）使用 MyGo 原生 UI 与签名更新。发版流程：**定版本号 → 同步 `mygo.json` 与 `CHANGELOG.md` → 提交推送 main → 打并推送附注 tag → 等 CI 构建上传 → 写 Release 更新日志**。安装包、更新归档、增量与 `update-<platform>.json` 清单由 tag 触发的 GitHub Actions 通过 `go tool mygo build -upload` 生成并上传到 draft release。

## 前置检查

```bash
git status --short
git fetch origin && git log --oneline -1 origin/main
gh auth status
gh api repos/JiangL1011/Veda --jq .permissions   # 需要 push 或 admin 为 true
go test ./... && go vet ./... && go tool mygo vet
```

- `gh` 账号必须有写权限，否则 `gh release edit` 会返回 404。
- 更新签名私钥保存在 GitHub Secrets 的 `MYGO_UPDATER_PRIVATE_KEY`（对应 `mygo.json` 的 `updates.publicKey`）；私钥丢失会导致已安装用户无法更新，任何情况下不要提交私钥。
- 网络偶发失败时对 `git push` / `gh` / `curl` 套重试循环。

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

推送 `main` 不触发构建；构建只由 `v*` tag、PR 或手动触发。

## 第 4 步：打 tag 并推送

```bash
git tag -a v0.3.0 -m "Veda 0.3.0" -m "<一两句本版要点>"
git push origin v0.3.0
```

- 必须是附注 tag（`-a`），带 `v` 前缀；应用内版本号不带 `v`。
- CI 在 tag 构建时会把 tag 版本写回 `mygo.json`，并校验 `CHANGELOG.md` 存在对应段落。

## 第 5 步：等 CI 构建完成

```bash
gh run list --limit 3
gh run view <run-id> --json status,conclusion -q '.status + " " + .conclusion'
```

- 不要用 `gh run watch`（网络断开后会误判）。
- 流水线：`draft-release`（tag）→ `build`（macOS arm64+amd64 与 Windows amd64）→ 通过 `go tool mygo build -upload` 上传到 draft release。
- 任一平台失败先报给用户；检查日志时注意 `MYGO_UPDATER_PRIVATE_KEY`、macOS 签名/公证与 Windows 签名 secrets 是否齐全。

## 第 6 步：在 Release 页面写更新日志

草稿写到 `.task/release-notes-vX.Y.Z.md`（`.task/` 已在 gitignore 中）。

格式固定：

- 三段标题：`## ✨ 新特性`、`## 🔧 优化`、`## 🐛 修复`。
- 每项一句话，不罗列实现细节；没有内容的段落整段删掉。
- 内容从两次 tag 之间提交总结；`feat` → 新特性，体验调整/精简/文案 → 优化，`fix` → 修复。

```bash
gh release edit v0.3.0 --notes-file .task/release-notes-vX.Y.Z.md
gh release view v0.3.0 --json tagName,isDraft,assets -q '.tagName, (.assets[].name)'
gh release view v0.3.0 --json body -q .body
```

- 确认 draft release 已发布（`isDraft=false`），且各平台安装包、归档、增量与 `update-<platform>.json` 清单已上传。
- 更新说明的中文 `CHANGELOG.md` 段落也会进入更新清单；保持一致。

## 收尾

- 向用户报告：commit、tag、CI run 结论、Release 链接与本版更新日志。
- 清理临时文件，保持工作区干净。

## 检查清单

- [ ] `gh` 当前账号有 push/admin 权限
- [ ] 版本号来自用户或已获确认
- [ ] `mygo.json` 与 `CHANGELOG.md` 同步完成
- [ ] main 与附注 tag 已推送
- [ ] CI `conclusion = success`，Release 已发布且资产齐全
- [ ] Release 正文为三段式、每项一句话、无空标题
- [ ] 工作区干净，临时文件已清理

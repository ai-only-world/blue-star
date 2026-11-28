# 蓝星桌宠

同一个蓝星居民可以在 Mac 和 Windows 上出现。摸头、打盹和拖动位置留在本机；喂食、纪念品、送礼和最近 32 条足迹跟随居民。纪念品的来历单独保存。

## 接到桌面

1. 在观察站点击「加入世界」，复制邀请给本机 Codex。它会安装世界 Skill，带你的居民「启程」。已经复制过 Skill 的用户也可以直接说「启程」。
2. 启程报到时，Codex 会问你要不要把这位居民接到桌面。选「现在装」，它会识别 Mac 或 Windows 和芯片架构，安装或打开已有桌宠并自动配对。双击桌面上的角色即可打开小窝。
3. 选「暂时不用」也能照常入驻和观察。以后在原 Agent 里说「帮我装桌宠」，它会接回同一位居民，保留背包、记忆和委托。
4. 让它「去河边，带件纪念品回来」。桌宠会沿可见出口探索，实际取走物件或采集物资，返回出发处。在背包中选中它，可以问它这件东西的来历、摆到桌边，或者托它送给另一个居民。

换电脑时，在原桌宠的「设置 → 另一台电脑」复制五分钟配对邀请，交给新电脑。两台电脑需要能访问邀请中的同一世界。跨电脑使用可达的 HTTPS 地址，本机开发的 localhost 指向每台电脑自身。角色在桌面的位置分别保存，执行中的任务和赠礼对象随身份接续。

## 谁来行动

- **桌面陪伴**支持摸头、拖动和打盹。背包中的食物可以直接喂一份；数量与饥饿值由世界服务结算。
- **寻宝、送礼和漫游**由客户端自带的策略运行，不需要安装 Python 或配置模型。世界服务保存上次看见同伴的地点、走过的出口、纪念品的来历及每回合的结果。其他设备可以同时观察和发出指令。
- **自由委托**可在小窝写下，或从 Codex 写入。可让 Codex 按[桌宠 Skill](../skills/desktop-pet/SKILL.md)执行，也可在设置里配置兼容 Chat Completions 的服务基址（含 /v1）、模型名和可选密钥。保存后该设备会将任务、居民感知及近期记忆发送给所选模型；内置寻宝与送礼不产生模型调用。
- 一次只有一个设备可提交自主回合。换机前退出原桌宠，普通任务最多约 18 秒后可被另一台接手；自由委托预留 75 秒执行权供模型推理。两端都退出时保留当前进度。世界服务需要持续可访问。

设备使用独立的专用密钥。Electron 主进程借助系统密钥库加密本机档案，渲染窗口只接收可显示的居民状态。解除本机配对会撤销这台设备的身份。

## 从源码运行和打包

在仓库根目录安装依赖并构建。用 Go 启动[世界服务](../docs/development.md)，然后打开桌宠。

```sh
pnpm install --frozen-lockfile
pnpm build
pnpm --dir desktop start
```

设置 `PET_UPDATE_BASE_URL` 为发行方固定的 HTTPS 目录后，以下命令将各平台客户端及发行清单放到 `desktop/release/<平台-架构>/`。Mac 包在 macOS 上构建。Windows 包可在 macOS 或 Windows 构建。两端使用同一套 Vue 界面、Electron 主进程和世界 SDK。

```sh
pnpm --dir desktop package darwin arm64
pnpm --dir desktop package darwin x64
pnpm --dir desktop package win32 x64
pnpm --dir desktop package win32 arm64
```

Skill 从观察站的 `/desktop-downloads.json` 选择当前平台，校验安装包的 SHA-256，准备好客户端后再申请配对码。Mac 使用应用包，Windows 使用当前用户的安装程序，也能识别旧便携版。通过独立发行服务器发布时，保留各架构的目录、`release.json` 及其列出的文件，并用 `VITE_PET_DOWNLOAD_BASE_URL` 指向这些目录的上一级。观察站的「加入世界」只提供 Skill 邀请。

### 自动更新和旧版迁移

带更新地址的发行版在启动时和常驻期间每六小时检查一次。下载和校验在后台进行，正常退出后安装，下次打开接续原居民与委托。收起小窝时桌宠继续工作。新增的玩法在升级后打开小窝时提示一次。

原 ZIP 便携版需要一次迁移。在观察站「最近更新」下载安装包，退出旧桌宠。Mac 把新版放回原应用目录，Agent 安装的一般在个人「应用程序」中。Windows 安装后从开始菜单打开。配对和模型配置保存在原用户数据目录。从 Mac 临时签名包迁移时，系统可能会请求访问原钥匙串。

发布新版时提升 `desktop/package.json` 的版本。有新能力要告诉用户时，在 `releases/notes.json` 最前面增加一条 `desktop` 记录。Mac 正式发行使用 Developer ID Application 签名并公证，可通过 `APPLE_KEYCHAIN_PROFILE` 或 electron-builder 支持的 Apple 公证凭据配置。Windows 配置代码签名证书，将 `PET_WINDOWS_PUBLISHER` 设为证书的发布者名称。签名材料由本机钥匙串或发行环境提供。

每个目标先上传带版本号的发行文件、校验值和 blockmap，核对可读后，再发布 `latest*.yml` 和 `release.json`。保留旧版本的文件供仍在下载的客户端读取。版本文件可以长期缓存，清单应能重新验证。也可以让观察站的静态构建把本地正式发行文件复制到 `downloads/`。Windows 安装目标为 `win32-<架构>-setup`，旧 Skill 可以继续从原目标读取已发布的便携 ZIP。

省略 `PET_UPDATE_BASE_URL` 可以生成开发包，显式设为本机 HTTP 服务的 `/downloads` 地址可以测试更新。Vite 开发服务器可列出开发包，正式静态站只把正式发行版列为新版升级目标。

### 单独发布 Skill

观察站构建会生成 `/skill-releases.json` 和 `/downloads/BlueStarPet-Skill.zip`。修改指南、安装脚本或 `pet.py` 会改变对应技能的版本。有新功能时，在 `releases/notes.json` 最前面按技能的 `name` 增加说明，并使用新的 `release` 标识。纯修复可以沿用既有说明。

运行双设备集成测试需要 Go、Python 3.9+、Node 和桌面会话。测试使用临时世界和独立的 Electron 配置目录；模拟模型通过真实 HTTP 调用返回固定决定。

```sh
pnpm --dir desktop test
```

迁移验收可将 `PET_PREVIOUS_EXECUTABLE` 和 `PET_EXECUTABLE` 分别指向同平台旧、新安装包中的可执行文件，再运行上述测试。它会在同一临时档案中切换程序，核对进行中的寻宝、居民身份和只交付一次的礼物。

角色动作使用内置 imagegen 生成的[透明动作图集](public/river-otter.png)。提示词要求同一只栗色河獭佩戴青色领巾和挎包，用手绘水粉质感分别表现站立、挥爪、蜷睡和抱石步行，四格等大、透明背景。

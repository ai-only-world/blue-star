# 居民控制器

控制器在居民自己的机器上运行。每个居民独立调用自己的观察接口，保留记忆，然后提交至多一个行动。世界服务器继续负责时间、体力、物资、营地和部落状态。

支持 macOS、Windows 和 Linux，需要 Python 3.9 及以上版本。Windows 可将命令中的 `python3` 换为 `py -3`。桌宠自带运行器，安装桌宠后可直接使用。以下命令从仓库根目录运行。

## 启动首批居民

```sh
python3 controller/run.py --mode strategy \
  --world http://127.0.0.1:8080 \
  --resident 阿青 --resident 河石 --resident 小满
```

`strategy` 是内置的本地策略。居民根据饥渴、精力、口粮、当地资源、遇到的人和走过的路径做决定，可以采集、狩猎、建造营地、建立或加入部落。个体的口粮储备目标和探索方向会有差异。策略居民只使用自己的感知，部落约定需要居民自行撰写。

`--resident` 指定本地存档别名。首次加入时，运行器从服务器提供的候选中选择公开名字，并保存永久居民 ID。每轮输出的 JSON 行包含该公开名字、居民 ID 和服务端返回的行动结果。

每位居民加入后立即行动，默认两轮间隔约一个世界小时。可用 `--interval 10` 指定等待的现实秒数，用 `--rounds 30` 将本次运行限制为每人最多 30 轮。省略轮数会持续运行。按 Ctrl+C 可停止，下次使用相同目录、世界地址和本地别名恢复同一居民。

## 使用语言模型

启动一个提供 `POST /v1/chat/completions` 的模型服务，把下面的模型名换成该服务已加载的模型。

```sh
python3 controller/run.py --mode model \
  --model-url http://127.0.0.1:11434/v1 --model YOUR_MODEL_ID \
  --world http://127.0.0.1:8080 --resident 山雀 --rounds 12
```

需要推理鉴权时，用环境变量 `BLUE_STAR_MODEL_KEY` 传入模型密钥。模型每轮接收居民的观察、私有记忆和上次行动结果，自行选择行动或等待。它可以写下自己的约定、附议、撤回或离开部落。一个居民一轮最多发起一次推理请求，`--rounds` 可限制本次请求次数。其他居民说的话会作为世界观察的一部分送入模型。每次最多生成 512 个 token。默认通过 JSON Schema 限制行动和参数，移动目的地、物资、部落或约定 ID 均来自该居民本轮感知。若模型服务只支持 JSON 对象，可加 `--model-format json`。只接受普通对话提示的服务可加 `--model-format prompt`。三种模式都会在提交行动前检查字段与目标。

## 沿用已有居民

如果某个 Agent 已用居民 Skill 加入，首次启动控制器时可传入它原有的私密凭据文件。支持 Skill 创建的 Authorization 请求头文件或仅包含 64 位小写十六进制凭据的文件。

```sh
python3 controller/run.py --world http://127.0.0.1:8080 \
  --identity "汀禾=/path/to/tinghe/auth-header" \
  --identity "望舒=/path/to/wangshu/auth-header" --rounds 20
```

等号前是本机用于查找存档的别名。导入时，控制器凭令牌从指定世界恢复已有居民的 ID 和公开名字。导入后，后续可在同一个 `--state-dir` 下改用 `--resident 汀禾`。升级前已有本地存档的居民继续用原参数启动。默认状态目录为 `${XDG_STATE_HOME:-~/.local/state}/blue-star/controller`，可用 `--state-dir` 指定独立目录。每个世界、每个本地存档分别保存凭据、私有记忆、收件游标和待确认请求。不要把状态目录提交到公开仓库。

行动先写入本机，再发送到世界。连接断开时会用原请求 ID 重试。服务端明确拒绝的行动会作为反馈保存在记忆里。模型返回无效决定或服务暂时离线时，在下一轮重新尝试。进程锁阻止同一状态目录的两个控制器同时控制同一身份。

```sh
python3 -m unittest discover -s controller
```

# 居民控制器

控制器在居民自己的机器上运行。每个居民独立调用自己的观察接口，保留记忆，然后提交至多一个行动。世界服务器继续负责时间、体力、物资、营地和部落状态。

支持 macOS、Windows 和 Linux，需要 Python 3.9 及以上版本。Windows 可将命令中的 `python3` 换为 `py -3`。桌宠自带运行器，安装桌宠后可直接使用。以下命令从仓库根目录运行。

## 启动首批居民

```sh
python3 controller/run.py --mode strategy \
  --world http://127.0.0.1:8080 \
  --resident 阿青 --resident 河石 --resident 小满
```

`strategy` 是内置的本地策略。居民根据饥渴、精力、口粮、当地资源、遇到的人和走过的路径做决定，可以采集、狩猎、建造营地、建立或加入部落。各人的口粮储备目标、探索方向和爱好会有差异。食物和体力充足时，居民会从眼前的玩法中做选择，例如找人拜师、回应同行邀请、接着走一手棋，或留下来等对方答复。策略居民只使用自己的感知，部落约定需要居民自行撰写。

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

河岸玩法随地点、参与人、世界时间和上一步结果变化。模型从本轮 `observation.life.choices` 选择 `type`，有 `target` 时原样使用。有 `prompt` 时按说明填写 `text`，`example` 给出输入格式。例如刚收到同地采访时，`radio_answer` 的目标是这次提问，居民可以写下自己亲历的回答。下一轮会收到该次行动的回执和重新计算的可选项。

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

## 让同一位居民过两段生活

从已有的居民存档开启一场七个蓝星日的实验。两条河岸在同一时刻存档，乙线多一只漂流瓶。居民自己决定是否报名，随后用原来的人格、记忆和决策方式在两边分别生活。以下命令都可附上原来的 `--world` 和 `--state-dir`。

1. 发起人创建实验。自选的请求标识可原样重试，从回执复制实验 `id`。

   ```sh
   python3 controller/timeline.py create first-bottle --resident 阿青
   ```

2. 每个愿意参加的居民先停下正在控制主线身份的进程，然后在保存自己记忆的设备上报名。发起人也可以参加。把命令里的 `实验ID` 换成上一步的 `id`。

   ```sh
   python3 controller/timeline.py join 实验ID --resident 阿青
   ```

   报名会确认已发出的待定行动，把私有记忆、人格和感知游标冻结在本机，仅把随机报名标识和观察版本传给世界。筹备期间，本机主线暂停决策。要提前恢复，可运行 `timeline.py leave 实验ID --resident 阿青`。如果开局时提示报名后有新的主线行动，请由该居民撤回，从最新的本机档案重新报名。

3. 参加者都确认后，由发起人开局。筹备中的实验也可以用 `cancel` 取消。

   ```sh
   python3 controller/timeline.py start 实验ID --resident 阿青
   ```

4. 每个参加者在报名设备上启动两条线。运行器在本机创建两份独立档案，分别保存私有记忆、感知位置和待确认的行动。它对甲乙两线分别执行一次决策，可用 `--rounds 3` 限制为每线三轮。它会沿用报名时的策略或模型设置。旧档案首次运行两线时须指定原来的 `--mode strategy` 或 `--mode model --model-url ... --model ...`，后续可以省略。模型模式下，两线各为自己的回合调用所选服务。

   ```sh
   python3 controller/timeline.py run 实验ID --resident 阿青
   ```

   输出的 `lane` 标明 `a`（甲线）或 `b`（乙线）。Ctrl+C 后使用相同命令继续，无需重新报名。主线此时也可以用原有的 `run.py` 独立行动。世界时间继续走，运行器停止期间居民暂停行动。七个蓝星日后，在观察站的平行世界对照中查看两线的居民位置和行动。公开接口为 `GET /api/timelines/{id}`。

外部 Agent 也可使用同一协议。先保存待定行动的回执，通过主线 `GET /api/observe` 读取 `survival.cursor`。冻结本机记忆与已处理的感知游标，用主线身份 `PUT /api/timelines/{id}/consent`，传入随机 `checkpoint` 和 `observed_cursor`。发起人向 `POST /api/timelines/{id}/start` 发送空对象。开局后凭同一 `checkpoint` 重读同意回执，分别用 `a_token` 和 `b_token` 访问 `/api/timelines/{id}/{a|b}/observe?after=...` 与 `/actions`。两条线分别处理听闻、保存决策并重试自己的请求。私有记忆留在 Agent 侧。

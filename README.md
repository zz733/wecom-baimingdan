# 企微回调消息接收服务 (WeCom Callback Server)

本工具基于 Go 语言编写，参考 [企业微信API自建应用配置企业可信IP绕过可信域名的方法](https://zhuanlan.zhihu.com/p/716949615) 提供的方案重写，主要用于建立一个临时的企业微信接收消息服务器（回调 URL）。该程序通过监听指定的端口接收企业微信回调推送的加密 XML 消息，支持回调签名验证、解密以及提取消息内容。

## 适用场景
- 无法申请已备案的企业域名，想要绕过企业微信自建应用必须验证域名的限制。
- 本地或云服务器测试环境，接收企业微信发送的文本、图片等内部系统应用消息（不需要立即回调回复消息）。

## 依赖与准备
由于本程序完全由 Go 语言实现并打包成独立的二进制文件，无需像 Python 那样安装运行时和依赖库。
- 如果你是开发者，需要本地安装 Go 环境。
- 如果你是使用者，只需获取对应系统架构的编译产物即可运行。

## 1. 配置文件 (`config.json`)

在与二进制文件同一级目录下，必须放置 `config.json` 文件，这是应用的核心配置参数：

```json
{
  "token": "你的随机Token",
  "encoding_aes_key": "你的随机EncodingAESKey",
  "corp_id": "你的企业CorpID",
  "port": ":8066"
}
```

- **token**: 在企业微信后台“设置接收消息服务器 URL”时随机生成的 Token 令牌。
- **encoding_aes_key**: 在企业微信后台“设置接收消息服务器 URL”时随机生成的 EncodingAESKey 密钥。
- **corp_id**: 企业微信后台“我的企业”最底部的企业 ID。
- **port**: 本地程序监听的端口号，如 `:8066`。注意前面要带冒号。

## 2. 编译指南 (针对开发者)

本代码不依赖 CGO，支持非常方便的交叉编译。

```bash
# 编译本地 MAC 版
go build -o wecom-baimingdan main.go

# 交叉编译 Linux amd64 版 (常用云服务器架构)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o wecom-baimingdan-linux-amd64 main.go

# 交叉编译 Windows amd64 版
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o wecom-baimingdan-windows-amd64.exe main.go
```

## 3. 部署与运行

将编译好的二进制文件（例如 `wecom-baimingdan-linux-amd64`）和 `config.json` 文件放在同一级目录中。

```bash
# 赋予执行权限 (Linux / Mac)
chmod +x wecom-baimingdan-linux-amd64

# 直接运行程序
./wecom-baimingdan-linux-amd64

# 或者后台运行 (nohup)
nohup ./wecom-baimingdan-linux-amd64 > console.log 2>&1 &
```

运行成功后，终端会打印出类似提示：`开始在端口 :8066 上监听...`。

## 4. 在企业微信后台进行配置

1. 打开企业微信管理后台。
2. 进入“应用管理” -> 找到或新建自建应用 -> 进入应用配置详情。
3. 点击“接收消息”板块的**设置API接收**（或“设置接收消息服务器URL”）。
4. 在 URL 输入框填写你的公网服务器地址，格式如：`http://171.128.100.151:8066/hook_path`（确保你的云服务器放行了 8066 端口的外网访问权限）。
5. 复制生成的 Token 和 EncodingAESKey 填写到本地的 `config.json` 文件并重启本程序。
6. 点击企业微信页面的“保存”，只要本程序运行正常且防火墙开放，页面会提示保存成功，企业微信会校验通过。

## 5. 消息接收与扩展业务逻辑

本程序在成功解密消息后，会做以下操作：

1. **日志记录**：会在同级目录生成或追加到 `qywx.log` 文件，格式如下：
   `[2024-10-23 12:00:00][ch0] UserID:发来的消息内容`
2. **异步执行外部脚本**：如果是文本或图片消息，程序会异步拉起同级目录下的 `command.py` 脚本（与原作者逻辑保持一致）：
   ```bash
   python3 command.py '发送者用户名' '文本内容或图片URL' '0' '0或1'
   ```
   *(如果需要修改为调用 Shell 或其他程序，可修改 `main.go` 中的 `executeCommand` 逻辑。如果没有该脚本，程序也不会崩溃，只是会在控制台打印 `外部命令执行失败`。)*

## 注意事项

1. 防火墙端口必须开启，建议使用云服务器。如果使用家用宽带，需要确保有动态公网 IP 并在路由器上设置端口映射。
2. 企业微信可能会对**已通过主体认证但失效**的企业微信账号有额外限制，目前该方案主要适用于**未认证的企业微信账号**或**单纯通过 URL 验证绕过可信域名限制**。

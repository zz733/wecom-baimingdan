package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/sbzhu/weworkapi_golang/wxbizmsgcrypt"
)

// Config 映射配置文件结构
type Config struct {
	Token          string `json:"token"`            // 对应回调模式中的Token
	EncodingAESKey string `json:"encoding_aes_key"` // 对应回调模式中的EncodingAESKey
	CorpID         string `json:"corp_id"`          // 对应企业信息中的企业ID
	Port           string `json:"port"`             // 本地监听端口，例如 ":8066"
}

// 全局配置实例
var appConfig Config

// WXMessage 映射企业微信回调消息的XML结构
type WXMessage struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   int64    `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Content      string   `xml:"Content"`
	PicUrl       string   `xml:"PicUrl"`
	MsgId        int64    `xml:"MsgId"`
	AgentID      int      `xml:"AgentID"`
}

// 全局加密/解密实例
var wxcpt *wxbizmsgcrypt.WXBizMsgCrypt

// main 主函数，启动HTTP服务
func main() {
	// 1. 读取配置文件
	configData, err := os.ReadFile("config.json")
	if err != nil {
		log.Fatalf("读取配置文件 config.json 失败: %v", err)
	}

	// 2. 解析配置文件
	if err := json.Unmarshal(configData, &appConfig); err != nil {
		log.Fatalf("解析配置文件失败: %v", err)
	}

	// 3. 初始化企业微信加密/解密实例
	wxcpt = wxbizmsgcrypt.NewWXBizMsgCrypt(appConfig.Token, appConfig.EncodingAESKey, appConfig.CorpID, wxbizmsgcrypt.XmlType)

	// 4. 注册回调路径的路由处理函数
	http.HandleFunc("/hook_path", hookPathHandler)

	fmt.Printf("开始在端口 %s 上监听...\n", appConfig.Port)
	if err := http.ListenAndServe(appConfig.Port, nil); err != nil {
		log.Fatalf("服务器启动失败: %v", err)
	}
}

// hookPathHandler 处理 /hook_path 路径的所有请求
func hookPathHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// 处理开启消息接收模式时的验证接口连通性请求
		handleGet(w, r)
	case http.MethodPost:
		// 处理实际接收的消息回调
		handlePost(w, r)
	default:
		// 只允许GET和POST方法
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

// handleGet 验证接口连通性（企业微信配置URL时触发）
func handleGet(w http.ResponseWriter, r *http.Request) {
	msgSignature := r.URL.Query().Get("msg_signature")
	timestamp := r.URL.Query().Get("timestamp")
	nonce := r.URL.Query().Get("nonce")
	echoStr := r.URL.Query().Get("echostr")

	// 验证签名并解密echoStr
	decryptedEchoStr, cryptErr := wxcpt.VerifyURL(msgSignature, timestamp, nonce, echoStr)
	if cryptErr != nil {
		fmt.Printf("ERR: 验证URL失败 (VerifyURL ret): %v\n", cryptErr.ErrMsg)
		w.Write([]byte("failed"))
		return
	}

	// 验证成功，返回解密后的明文
	w.Write(decryptedEchoStr)
}

// handlePost 实际接收企业微信发送的消息
func handlePost(w http.ResponseWriter, r *http.Request) {
	msgSignature := r.URL.Query().Get("msg_signature")
	timestamp := r.URL.Query().Get("timestamp")
	nonce := r.URL.Query().Get("nonce")

	// 读取POST请求的Body密文数据
	body, err := io.ReadAll(r.Body)
	if err != nil {
		fmt.Printf("ERR: 读取请求体失败: %v\n", err)
		w.Write([]byte("failed"))
		return
	}
	defer r.Body.Close()

	// 验证签名并解密接收到的XML消息
	msg, cryptErr := wxcpt.DecryptMsg(msgSignature, timestamp, nonce, body)
	if cryptErr != nil {
		fmt.Printf("ERR: 消息解密失败 (DecryptMsg ret): %v\n", cryptErr.ErrMsg)
		w.Write([]byte("failed"))
		return
	}

	// 解析解密后的XML
	var wxMsg WXMessage
	if err := xml.Unmarshal(msg, &wxMsg); err != nil {
		fmt.Printf("ERR: XML解析失败: %v\n", err)
		w.Write([]byte("failed"))
		return
	}

	// 消息接收日志
	logFile, err := os.OpenFile("qywx.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("ERR: 无法打开日志文件: %v\n", err)
	} else {
		defer logFile.Close()
		timeStr := time.Now().Format("2006-01-02 15:04:05")

		// 根据消息类型处理业务逻辑
		if wxMsg.MsgType == "text" {
			// 文本消息
			logStr := fmt.Sprintf("[%s][ch0] %s:%s\n", timeStr, wxMsg.FromUserName, wxMsg.Content)
			logFile.WriteString(logStr)

			// 异步执行外部命令进行业务处理
			go executeCommand(wxMsg.FromUserName, wxMsg.Content, 0, 0)

		} else if wxMsg.MsgType == "image" {
			// 图片消息
			logStr := fmt.Sprintf("[%s][ch0] %s:图片消息\n", timeStr, wxMsg.FromUserName)
			logFile.WriteString(logStr)

			// 异步执行外部命令进行业务处理
			go executeCommand(wxMsg.FromUserName, wxMsg.PicUrl, 0, 1)
		}
	}

	// 企业微信要求接收成功后必须返回"ok"
	w.Write([]byte("ok"))
}

// executeCommand 异步执行外部业务处理脚本
func executeCommand(name, msg string, ch int, msgType int) {
	// 构建命令行，保持与原Python脚本一致的参数传递
	cmdStr := fmt.Sprintf("python3 command.py '%s' '%s' '%d' '%d'", name, msg, ch, msgType)
	
	// 在 MAC 下使用 sh -c 执行命令
	cmd := exec.Command("sh", "-c", cmdStr)
	
	// 运行命令
	err := cmd.Run()
	if err != nil {
		fmt.Printf("ERR: 外部命令执行失败: %v (命令: %s)\n", err, cmdStr)
	}
}
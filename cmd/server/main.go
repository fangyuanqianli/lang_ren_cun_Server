// LangRenCun —— 狼人村游戏服务器（Go 版）。
// 与 Java 版本（E:\workspace_self\GhostInSchool）协议二进制兼容：
// WebSocket(8655) + [4B 大端 length(含自身)] [4B 大端 msgId] + protobuf body。
//
// 网络层由 gorilla/websocket 负责握手与帧收发（RFC 6455），
// 本文件只做：HTTP 路由 → 会话注册 → 收包循环 → 断线清理。
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"langrencun/internal/game"
	"langrencun/internal/session"
	"langrencun/internal/ws"
)

var (
	port  = flag.Int("port", 8655, "监听端口")
	day   = flag.Int("day", 30, "白天秒数（联调可缩短）")
	night = flag.Int("night", 20, "夜晚秒数（联调可缩短）")
	quiet = flag.Bool("quiet", false, "静默模式（未注册消息不打印）")
)

func main() {
	flag.Parse()

	reg := session.NewRegistry()
	mgr := game.NewManager(reg, *day, *night)
	mgr.QuietUnknown = *quiet

	// 任意路径都走同一个握手处理器（对齐 Java WebSocketServerProtocolHandler("/", true)）
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handleConn(w, r, reg, mgr)
	})
	srv := &http.Server{
		Addr:              ":" + itoa(*port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second, // 慢速握手不占死连接
	}

	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		// 双击运行时控制台随进程退出而关闭，必须停一下让人看到原因
		fmt.Printf("\n[启动失败] 端口 %d 监听失败: %v\n", *port, err)
		if isAddrInUse(err) {
			fmt.Printf("最常见原因：已经有一个 LangRenCun 服务器在运行（占用端口 %d）。\n", *port)
			fmt.Println("请勿重复启动；先关掉旧实例（任务管理器找 LangRenCun.exe，或在它的窗口按 Ctrl+C）再启动本程序。")
		}
		fmt.Println("\n按回车键关闭此窗口…")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}

	log.Printf("LangRenCun Go 服务器启动 端口=%d 白天=%ds 黑夜=%ds", *port, *day, *night)
	fmt.Println("=============================================")
	fmt.Printf("  狼人村服务器运行中  ws://127.0.0.1:%d\n", *port)
	fmt.Printf("  白天 %d 秒 / 黑夜 %d 秒\n", *day, *night)
	fmt.Println("  保持本窗口开着 = 服务器运行；")
	fmt.Println("  关闭窗口或按 Ctrl+C = 停止服务器")
	fmt.Println("=============================================")

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP 服务退出: %v", err)
		}
	}()

	// 优雅关闭：Ctrl+C 关闭监听并断开存量连接（客户端会自行重连/回大厅）
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	log.Println("收到退出信号，关闭监听与存活连接")
	_ = srv.Close()
}

// handleConn 握手 → 注册会话 → 收包循环 → 断线清理（每连接一个 goroutine）
func handleConn(w http.ResponseWriter, r *http.Request, reg *session.Registry, mgr *game.Manager) {
	c, err := ws.Accept(w, r)
	if err != nil {
		log.Printf("[warn] WebSocket 握手失败 remote=%s: %v", r.RemoteAddr, err)
		return
	}
	sess := reg.Register(c)
	defer func() {
		mgr.OnDisconnected(sess.ID)
		c.Close()
	}()
	err = c.Serve(func(payload []byte) {
		msgID, body, perr := parseFrame(payload)
		if perr != nil {
			log.Printf("[warn] 会话rid=%d 坏帧: %v", sess.ID, perr)
			return
		}
		mgr.Dispatch(sess, msgID, body)
	})
	if err != nil && !errors.Is(err, ws.ErrClosed) {
		log.Printf("[info] 会话rid=%d 连接结束: %v", sess.ID, err)
	}
}

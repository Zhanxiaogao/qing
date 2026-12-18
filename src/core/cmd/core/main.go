// Command core 是 qing 的抓包内核入口。
//
// 用法：
//
// go run ./cmd/core -addr :9000 -certdir ~/.qing
//
// 启动后会：
// - 生成/加载根 CA（路径打印在日志里，需手动信任）
// - 在指定端口启动 MITM 代理
// - 提供本地 HTTP API 供 UI 获取流量/管理规则（见 api.go）
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/uisrv"
)

func main() {
	addr := flag.String("addr", ":9000", "代理监听地址")
	apiAddr := flag.String("api", "127.0.0.1:9001", "本地管理 API 监听地址")
	certDir := flag.String("certdir", defaultCertDir(), "CA 证书存放目录")
	flag.Parse()
	uisrv.ApplyDefaultMemLimit()

	cm, err := certmgr.NewManager(*certDir)
	if err != nil {
		log.Fatalf("初始化证书管理器失败: %v", err)
	}
	log.Printf("根 CA 证书路径: %s", cm.CAPEMPath())
	log.Printf("提示：首次使用需将该证书安装并信任，才能解密 HTTPS")

	// 解析 -addr（形如 :9000）得到初始监听 IP 与端口
	ip, port := parseAddr(*addr)

	srv := proxy.New(*addr, cm)
	// ：监视 hosts 文件变化 ⇒ 清上游闲置连接（否则改 hosts 后仍打到旧地址）。
	// 见 internal/proxy/hostswatch.go。只读监视，不改任何系统状态。
	srv.StartHostsWatch("", 0)
	// FUNC-10：启动时载入上次保存的重写规则，避免重启后规则丢失
	if n := len(srv.LoadRules()); n > 0 {
		log.Printf("已从磁盘恢复 %d 条重写规则", n)
	}
	// ：载入重写总开关与文件夹分组。
	// 必须放在 LoadRules 之后（它内部会重建规则快照，重建依赖 s.rules 已装载）。
	//
	// 修复：这里原先漏了本调用 —— 本内核是**界面自验专用**的，
	// 漏掉会导致「自验里看到的 总开关/文件夹 行为」与真实程序（cmd/desktop 有调用）
	// 不一致：自验里文件夹永远是空的，于是接口数据丢失那类问题根本暴露不出来。
	srv.LoadRewriteConfig()

	// 网关：自验内核同样要认这份配置，否则 headless 断言里
	// 「网关绕行不抓包」这类行为永远复现不出来。
	srv.LoadGatewayConfig()
	// 反向代理：与网关同理，自验内核也要认这份配置。
	srv.LoadReverseProxyConfig()
	// 网速限制：自验内核同样要认这份配置，否则 headless 断言里
	// 「限速生效 / 丢包失败」这类行为永远复现不出来。
	srv.LoadThrottleConfig()
	// ：载入扩展拦截器（镜像 / 脚本）的配置与规则。
	// 与 LoadRewriteConfig 同理放在 LoadRules 之后；两个都是各自独立的重建，
	// 顺序只要求「配置在规则之后」或「规则在配置之后」成对出现即可 ——
	// 这里先规则后配置，与 desktop 保持一致（desktop 漏调用过一次，见上面的注释）。
	srv.LoadExtRules()
	srv.LoadExtConfig()
	// ：AI 独立配置 / 改动台账 / 设备注册表（MCP「AI 独立功能」）。
	srv.LoadAIConfig()
	srv.LoadAIChanges()
	srv.LoadDevices()
	// 自动高亮规则：把磁盘上的配置读进原子快照（见 internal/proxy/autohl.go）。
	srv.InitAutoHL()
	api := uisrv.New(srv, cm, uisrv.Config{
		ProxyType:   "http",
		ListenIP:    ip,
		Port:        port,
		AutoDecrypt: true,
		Theme:       "dark",
		// 需求3：启动是否抓包由「自动调试」决定（默认关闭）
		Capturing:            false,
		AutoDebug:            false,
		EnforceCertTrustGate: os.Getenv("QING_CERT_GATE") == "1",
	})
	// 代理端口直连入口：手机访问 http://<抓包IP>:<抓包端口>/ 直接回证书安装页
	srv.SetDirectHandler(api.CertPortalHandler())

	// 由 uisrv 统一启动 HTTP 代理（保持配置单一数据源）
	go func() {
		log.Printf("MITM HTTP 代理已启动，监听 %s", *addr)
		if err := srv.Start(); err != nil {
			log.Printf("代理监听结束: %v", err)
		}
	}()

	go func() {
		log.Printf("管理 API 与界面已启动，监听 http://%s", *apiAddr)
		api.StartAIScheduler() // AI 定时任务调度器（幂等）
		if err := api.ListenAndServe(*apiAddr); err != nil {
			log.Fatalf("API 启动失败: %v", err)
		}
	}()

	// 等待退出信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("正在关闭...")
	srv.Shutdown()
}

func defaultCertDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "./certs"
	}
	return home + "/.qing/certs"
}

// parseAddr 把 ":9000" 或 "127.0.0.1:9000" 拆成 IP 与端口。
func parseAddr(addr string) (string, int) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return "127.0.0.1", 9000
	}
	if host == "" {
		// 完整性修复 #1：空 host（形如 ":9000"）不再隐式扩大为全网卡。
		// 原行为会让无窗口内核默认监听 0.0.0.0 —— 局域网内任何人都能把它
		// 当开放代理用。只有显式写 0.0.0.0 才开放所有网卡。
		host = "127.0.0.1"
	}
	var port int
	fmt.Sscanf(portStr, "%d", &port)
	if port == 0 {
		port = 9000
	}
	return host, port
}

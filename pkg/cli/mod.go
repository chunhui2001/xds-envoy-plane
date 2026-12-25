package cli

import (
	"fmt"
	"log"
	"net"
	"os"
	"runtime"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/klauspost/cpuid/v2"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"

	_ "xds-envoy-plane/pkg/stdout"
)

var (
	Name   = "N/a"
	Author = "N/a"
	Commit = "N/a"
	Time   = ""
)

var Cli CLI

type CLI struct {
	ConfigFile string `help:"config file, default: 'bootstrap.yaml'" short:"c"`
	Role       string `help:"process role: all | xds | sidecar" short:"r"`
}

func init() {
	if strings.HasSuffix(os.Args[0], ".test") {
		return
	}

	ctx := kong.Parse(&Cli,
		kong.Name("xDS Control Plane"),
		kong.Description("Rust clap style CLI in Go using kong."),
	)

	// Run subcommand
	if err := ctx.Run(&Cli); err != nil {
		log.Printf("error=%v", err)
	}
}

func (c *CLI) Run() error {
	// 设置命令行参数
	cliResolver()

	return nil
}

func cliResolver() {
	if Cli.ConfigFile == "" {
		Cli.ConfigFile = "./bootstrap.yaml"
	}

	c := conf.Init(Cli.ConfigFile)

	if Cli.Role != "" {
		c.Server.Role = Cli.Role
	}

	if c != nil {
		logx.Init(&c.Logger)

		os.Setenv("TZ", c.Server.ServerTimeZone)
	}

	log.Printf("Config: File=%s, Timezone=%s, Role=%s, plane_id=%s", Cli.ConfigFile, c.Server.ServerTimeZone, c.Server.EffectiveRole(), c.Server.EffectivePlaneID())
	log.Printf("Logger: LogOutput=%s, LogDir=%s", c.Logger.LogOutput, c.Logger.LogFile())

	info()
}

func info() {
	log.Printf("---------------------- X -----------------------")
	log.Printf("%s: %s", fmt.Sprintf("%-20s", "Name"), Name)
	log.Printf("%s: %s", fmt.Sprintf("%-20s", "Author"), Author)
	log.Printf("%s: %s", fmt.Sprintf("%-20s", "Commit"), Commit)
	log.Printf("%s: %s", fmt.Sprintf("%-20s", "Time"), Time)

	log.Printf("------------------- CPU INFO -------------------")
	log.Printf("%s: %s", fmt.Sprintf("%-20s", "Hostname"), Hostname())
	log.Printf("%s: %s", fmt.Sprintf("%-20s", "OutboundIP"), OutboundIP())

	// ---------------- 操作系统 ----------------
	hostInfo, _ := host.Info()
	log.Printf("%s: %s", fmt.Sprintf("%-16s", "操作系统"), hostInfo.OS)

	// ---------------- 架构 ----------------
	log.Printf("%s: %s", fmt.Sprintf("%-15s", "处理器架构"), runtime.GOARCH)

	// ---------------- CPU 信息 ----------------
	logicalCPU, _ := cpu.Counts(true)
	physicalCPU, _ := cpu.Counts(false)

	cpuInfos, _ := cpu.Info()

	log.Printf("%s: %d", fmt.Sprintf("%-16s", "逻辑CPU数量"), logicalCPU)
	log.Printf("%s: %d", fmt.Sprintf("%-16s", "物理CPU数量"), physicalCPU)

	if len(cpuInfos) > 0 {
		log.Printf("%s: %d", fmt.Sprintf("%-17s", "总核数"), cpuInfos[0].Cores)
		log.Printf("%s: %s", fmt.Sprintf("%-18s", "CPU厂商"), cpuInfos[0].VendorID)
		log.Printf("%s: %s", fmt.Sprintf("%-18s", "CPU型号"), cpuInfos[0].ModelName)
	}

	// ---------------- 内存 ----------------
	vmem, _ := mem.VirtualMemory()
	swap, _ := mem.SwapMemory()

	log.Printf("%s: %.2f GB", fmt.Sprintf("%-17s", "总内存"), float64(vmem.Total)/1024/1024/1024)
	log.Printf("%s: %.2f GB", fmt.Sprintf("%-14s", "Swap(交换分区)总量"), float64(swap.Total)/1024/1024/1024)

	//---------------- CPU 指令集 ----------------
	log.Printf("%s: %t", fmt.Sprintf("%-18s", "支持SSE?"), cpuid.CPU.Supports(cpuid.SSE))
	log.Printf("%s: %t", fmt.Sprintf("%-18s", "支持AVX?"), cpuid.CPU.Supports(cpuid.AVX))

	// ---------------- 超线程 ----------------
	// 简单判断：逻辑核 > 物理核
	log.Printf("%s: %t", fmt.Sprintf("%-18s", "支持HyperThreading?"), logicalCPU > physicalCPU)
	log.Printf("------------------------------------------------")

	// // 首次读取IO计数器
	// ioCounters1, err := disk.IOCounters()

	// if err != nil {

	// 	return
	// }

	// // 等待一段时间
	// time.Sleep(20 * time.Second)

	// // 第二次读取IO计数器
	// ioCounters2, err := disk.IOCounters()

	// if err != nil {

	// 	return
	// }

	// log.Printf("--------------------- IOPS ---------------------")

	// // 计算IOPS
	// for name, counter1 := range ioCounters1 {
	// 	if counter2, ok := ioCounters2[name]; ok {
	// 		readIOPS := counter2.ReadCount - counter1.ReadCount
	// 		writeIOPS := counter2.WriteCount - counter1.WriteCount

	// 		totalIOPS := readIOPS + writeIOPS

	// 		log.Printf("Disk: %s", name)
	// 		log.Printf("Read IOPS: %d", readIOPS)
	// 		log.Printf("Write IOPS: %d", writeIOPS)
	// 		log.Printf("Total IOPS: %d", totalIOPS)
	// 		log.Printf("Read Bytes: %.2f MB/s", float64(counter2.ReadBytes-counter1.ReadBytes)/1024/1024)
	// 		log.Printf("Write Bytes: %.2f MB/s", float64(counter2.WriteBytes-counter1.WriteBytes)/1024/1024)
	// 	}
	// }

}

func Hostname() string {
	hostname, _ := os.Hostname()
	return hostname
}

func OutboundIP() net.IP {
	conn, _ := net.Dial("udp", "8.8.8.8:80")
	defer conn.Close()

	localAddr := conn.LocalAddr().(*net.UDPAddr)

	return localAddr.IP
}

package cli

import (
	"log"
	"os"
	"strings"

	"github.com/alecthomas/kong"

	"xds-envoy/pkg/conf"
	"xds-envoy/pkg/logx"

	_ "xds-envoy/pkg/stdout"
)

var Cli CLI

type CLI struct {
	ConfigFile string `help:"config file folder, default: 'bootstrap.yaml'" short:"c"`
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

	if c != nil {
		logx.Init(&c.Logger)
	}

	log.Printf("Config: File=%s", Cli.ConfigFile)
}

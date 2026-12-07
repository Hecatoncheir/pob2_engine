package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Hecatoncheir/pob2_engine/internal/pob"
	"github.com/Hecatoncheir/pob2_engine/internal/transport/cli"
)

func main() { os.Exit(run()) }

func run() int {
	if len(os.Args) > 1 && os.Args[1] == "_pob-lua" {
		return exitCode(pob.RunWorker(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "_workbench-lua" {
		return exitCode(pob.RunWorkbenchWorker(os.Args[2:]))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return exitCode(cli.Run(ctx, commandArgs(os.Args[0], os.Args[1:]), os.Stdin, os.Stdout, os.Stderr))
}

func commandArgs(executable string, args []string) []string {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(executable)), ".exe")
	if name == "pob2mcp" && !(len(args) == 1 && args[0] == "--version") {
		return append([]string{"pob2mcp"}, args...)
	}
	return args
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, err)
	var usage *cli.UsageError
	if errors.As(err, &usage) {
		return 2
	}
	var result *cli.ResultStatusError
	if errors.As(err, &result) {
		if result.Status == "partial" {
			return 4
		}
		return 3
	}
	return 1
}

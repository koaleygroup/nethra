package main

import (
	"os"

	"github.com/koaleygroup/nethra/internal/command"
)

func main() {
	os.Exit(command.Main(command.NewDaemonCommand()))
}

package main

import (
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/koaleygroup/nethra/internal/command"
)

func main() {
	os.Exit(command.Main(command.NewHubCommand()))
}

// Command niptuck is the Niptuck binary: the bridge, the CLI the /niptuck
// skill runs, and the plugin's hooks.
package main

import (
	"io"
	"os"

	"github.com/joelmoss/niptuck/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.OSEnv()))
}

func run(args []string, stdout, stderr io.Writer) int {
	env := cli.OSEnv()
	env.Stdout, env.Stderr = stdout, stderr
	return cli.Run(args, env)
}

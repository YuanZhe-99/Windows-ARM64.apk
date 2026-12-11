package main

import (
	"fmt"
	"os"
)

// main dispatches artprep subcommands (`sdk33` and `aosp`) for native Windows
// ARM64 ART source and runtime input preparation.
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: artprep <sdk33|aosp> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "sdk33":
		err = runSDK33(os.Args[2:])
	case "aosp":
		err = runAOSP(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "artprep: unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "artprep %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

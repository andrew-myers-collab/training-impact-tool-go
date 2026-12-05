// Command trainimpact lists the roles and people who must retrain when a
// controlled document changes revision, and the open training gaps.
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

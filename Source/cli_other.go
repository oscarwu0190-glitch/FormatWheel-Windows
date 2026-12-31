//go:build !windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("test CLI: ACTION FILE...")
		return
	}
	r := runAction(os.Args[2:], os.Args[1])
	b, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(b))
	if len(r.Errors) > 0 {
		os.Exit(1)
	}
}

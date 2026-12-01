// Command kyrin transfers text through a ciphertext-only HTTPS relay.
package main

import (
	"context"
	"kyrinbox/internal/client"
	"os"
)

func main() { app := client.CLI{}; os.Exit(app.Run(context.Background(), os.Args[1:])) }

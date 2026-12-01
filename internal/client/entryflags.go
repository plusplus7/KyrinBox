package client

import (
	"encoding/base64"
	"flag"
	"strings"
)

// Entry IDs are opaque base64url strings and can start with '-'. Preserve them
// as positionals without requiring users to know flag-parser escape syntax.
func parseEntryFlags(f *flag.FlagSet, args []string) error {
	for i := 0; i < len(args); i++ {
		v := args[i]
		if v == "--" {
			break
		}
		if v == "--account" || v == "-account" || v == "--key" || v == "-key" || v == "--file" || v == "-file" || v == "--output" || v == "-output" {
			i++
			continue
		}
		if strings.HasPrefix(v, "-") {
			raw, e := base64.RawURLEncoding.DecodeString(v)
			if e == nil && len(raw) == 16 && base64.RawURLEncoding.EncodeToString(raw) == v {
				copyArgs := append([]string{}, args[:i]...)
				copyArgs = append(copyArgs, "--")
				copyArgs = append(copyArgs, args[i:]...)
				return f.Parse(copyArgs)
			}
		}
	}
	return f.Parse(args)
}

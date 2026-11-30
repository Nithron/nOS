package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// secretArg reads a pairing link or token given as a flag: "-" reads it
// from standard input, "@path" from a file, anything else is the value
// itself, which other users can see in the process list (pre-v1 #78), so
// it is taken with a warning.
func secretArg(name, v string, stdin io.Reader, warn func(string)) (string, error) {
	switch {
	case v == "-":
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("--%s -: %w", name, err)
		}
		return strings.TrimSpace(line), nil
	case strings.HasPrefix(v, "@"):
		b, err := os.ReadFile(v[1:])
		if err != nil {
			return "", fmt.Errorf("--%s: %w", name, err)
		}
		return strings.TrimSpace(string(b)), nil
	case v != "":
		warn(fmt.Sprintf("--%s on the command line is visible to other users of this computer (the process list); give it as --%s - (standard input) or --%s @file", name, name, name))
	}
	return v, nil
}

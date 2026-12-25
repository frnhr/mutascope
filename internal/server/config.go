package server

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// environmentVariable is how an Include pattern names a variable.
var environmentVariable = regexp.MustCompile(`\$\{\w+\}`)

// maximumIncludeDepth is how deep Include directives are followed, as in
// OpenSSH.
const maximumIncludeDepth = 16

// configFiles is what an SSH configuration file and the files it includes say
// about hosts.
type configFiles struct {
	// names are the names given to hosts, in the order of the configuration.
	// Patterns, such as *.example.com, are left out.
	names []string
	// text is the content of all files, to tell whether anything has changed.
	text string
}

// readConfig reads an SSH configuration file. A file that does not exist is an
// empty configuration.
//
// It only collects names. What the configuration says about a host is for ssh
// itself to answer; see resolve.
func readConfig(path string) (configFiles, error) {
	var config configFiles
	err := config.read(path, filepath.Dir(path), 0)
	return config, err
}

// read adds one file. Relative Include patterns start at directory.
func (c *configFiles) read(path, directory string, depth int) error {
	if depth > maximumIncludeDepth {
		return fmt.Errorf("too many nested Include directives at %s", path)
	}
	content, err := os.ReadFile(path) //nolint:gosec // The user's own configuration names the files.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("unable to read the SSH configuration: %w", err)
	}
	c.text += path + "\n" + string(content) + "\n"

	for line := range strings.Lines(string(content)) {
		keyword, arguments := splitLine(line)
		switch keyword {
		case "host":
			for _, name := range arguments {
				// A leading dash would make ssh read the name as an option.
				if !strings.ContainsAny(name, "*?!") && !strings.HasPrefix(name, "-") {
					c.names = append(c.names, name)
				}
			}
		case "include":
			for _, pattern := range arguments {
				if err := c.include(pattern, directory, depth); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (c *configFiles) include(pattern, directory string, depth int) error {
	missing := false
	pattern = environmentVariable.ReplaceAllStringFunc(pattern, func(name string) string {
		value, known := os.LookupEnv(name[2 : len(name)-1])
		missing = missing || !known
		return value
	})
	if missing {
		// As OpenSSH does it.
		return nil
	}
	if rest, inHome := strings.CutPrefix(pattern, "~/"); inHome {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("unable to find the home directory: %w", err)
		}
		pattern = filepath.Join(home, rest)
	} else if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(directory, pattern)
	}
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("invalid Include pattern %q: %w", pattern, err)
	}
	for _, path := range paths {
		if err := c.read(path, directory, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// splitLine splits a configuration line into its lower-case keyword and its
// arguments. A comment or a blank line has no keyword.
func splitLine(line string) (keyword string, arguments []string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", nil
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	keyword = strings.ToLower(line[:end])
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimLeft(strings.TrimPrefix(rest, "="), " \t")

	return keyword, splitArguments(rest)
}

// splitArguments splits arguments as OpenSSH does: words can have single or
// double quotes in them, and a backslash escapes a quote, another backslash,
// or a space outside quotes. A word that starts with # starts a comment.
func splitArguments(text string) []string {
	var arguments []string
	for {
		text = strings.TrimLeft(text, " \t")
		if text == "" || text[0] == '#' {
			return arguments
		}
		var argument strings.Builder
		var quote byte
		position := 0
		for ; position < len(text); position++ {
			character := text[position]
			if character == '\\' && position+1 < len(text) {
				next := text[position+1]
				if next == '\'' || next == '"' || next == '\\' || (next == ' ' && quote == 0) {
					argument.WriteByte(next)
					position++
					continue
				}
			}
			if quote == 0 && (character == ' ' || character == '\t') {
				break
			}
			switch {
			case quote == 0 && (character == '"' || character == '\''):
				quote = character
			case quote != 0 && character == quote:
				quote = 0
			default:
				argument.WriteByte(character)
			}
		}
		arguments = append(arguments, argument.String())
		text = text[position:]
	}
}

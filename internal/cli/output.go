package cli

import (
	"encoding/json"
	"io"
)

// writeJSON writes value as one indented JSON document followed by a newline.
func writeJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

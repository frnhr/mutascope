package server

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"time"

	"github.com/mutagen-io/mutagen/pkg/agent/transport"
)

// ownTree makes a command take the programs that it starts with it when it is
// cancelled. It also keeps its console window from appearing.
func ownTree(command *exec.Cmd) {
	command.SysProcAttr = transport.ProcessAttributes()
	command.Cancel = func() error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		kill := exec.CommandContext(ctx, "taskkill", "/T", "/F", "/PID", strconv.Itoa(command.Process.Pid)) //nolint:gosec // The process is ours.
		kill.SysProcAttr = transport.ProcessAttributes()
		return errors.Join(kill.Run(), command.Process.Kill())
	}
}

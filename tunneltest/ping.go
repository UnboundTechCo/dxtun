package tunneltest

import (
	"context"
	"os/exec"
	"runtime"
	"time"
)

// AnswersPings tells whether this computer answers a ping to itself. A
// firewall may keep it from that.
func AnswersPings() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	once := "-c"
	if runtime.GOOS == "windows" {
		once = "-n"
	}
	return exec.CommandContext(ctx, "ping", once, "1", "127.0.0.1").Run() == nil
}

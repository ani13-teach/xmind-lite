//go:build windows && !production

package desktop

import (
	"os"
	"strconv"
)

func browserArguments() []string {
	port, err := strconv.Atoi(os.Getenv("XMIND_DESKTOP_DEBUG_PORT"))
	if err != nil || port < 1024 || port > 65535 {
		return nil
	}
	return []string{"--remote-debugging-port=" + strconv.Itoa(port), "--remote-debugging-address=127.0.0.1"}
}

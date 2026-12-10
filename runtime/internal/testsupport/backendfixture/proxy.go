package backendfixture

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
)

// Forward carries a backend's Frame process wire between the stdio Runtime
// launched and a unit the test serves on a loopback address.
func Forward(ctx context.Context, address string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	go func() {
		_, err := io.Copy(conn, os.Stdin)
		// Runtime closing stdin ends the unit the same way on the far side.
		_ = errors.Join(err, conn.(*net.TCPConn).CloseWrite())
	}()
	_, err = io.Copy(os.Stdout, conn)
	return err
}

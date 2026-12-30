//go:build windows

package main

import (
	"net"
	"syscall"
)

// enableBroadcast ativa SO_BROADCAST no socket UDP. No Windows o fd e um
// syscall.Handle e SetsockoptInt espera int32 como valor.
func enableBroadcast(pc net.PacketConn) error {
	uc, ok := pc.(*net.UDPConn)
	if !ok {
		return nil
	}
	rc, err := uc.SyscallConn()
	if err != nil {
		return err
	}
	var sErr error
	cErr := rc.Control(func(fd uintptr) {
		sErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	})
	if cErr != nil {
		return cErr
	}
	return sErr
}

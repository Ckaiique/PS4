//go:build !windows

package main

import (
	"net"
	"syscall"
)

// enableBroadcast ativa SO_BROADCAST no socket UDP para que WriteTo possa
// mandar para enderecos broadcast (255.255.255.255 e broadcasts dirigidos).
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
		sErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	})
	if cErr != nil {
		return cErr
	}
	return sErr
}

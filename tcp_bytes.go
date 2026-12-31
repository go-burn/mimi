package main

import "net"

type tcpBytes struct {
	sent, retrans uint64
}

func readTCPBytes(c *net.TCPConn) (tcpBytes, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return tcpBytes{}, err
	}
	var counters tcpBytes
	var readErr error
	err = raw.Control(func(fd uintptr) { counters, readErr = socketTCPBytes(fd) })
	if err != nil {
		return tcpBytes{}, err
	}
	return counters, readErr
}

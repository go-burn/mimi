package main

import "golang.org/x/sys/unix"

func socketTCPBytes(fd uintptr) (tcpBytes, error) {
	info, err := unix.GetsockoptTCPConnectionInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_CONNECTION_INFO)
	if err != nil {
		return tcpBytes{}, err
	}
	return tcpBytes{info.Txbytes, info.Txretransmitbytes}, nil
}

package main

import "golang.org/x/sys/unix"

func socketTCPBytes(fd uintptr) (tcpBytes, error) {
	info, err := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
	if err != nil {
		return tcpBytes{}, err
	}
	return tcpBytes{info.Bytes_sent, info.Bytes_retrans}, nil
}

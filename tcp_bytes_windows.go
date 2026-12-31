package main

import (
	"encoding/binary"
	"io"

	"golang.org/x/sys/windows"
)

func socketTCPBytes(fd uintptr) (tcpBytes, error) {
	// Windows SDK mstcpip.h 的 TCP_INFO_v0，BytesOut 和 BytesRetrans 分别位于偏移 48 和 68。
	const sioTCPInfo = windows.IOC_INOUT | windows.IOC_VENDOR | 39
	var version [4]byte
	var info [88]byte
	var n uint32
	err := windows.WSAIoctl(windows.Handle(fd), sioTCPInfo, &version[0], 4, &info[0], uint32(len(info)), &n, nil, 0)
	if err != nil {
		return tcpBytes{}, err
	}
	if n < 72 {
		return tcpBytes{}, io.ErrUnexpectedEOF
	}
	return tcpBytes{binary.LittleEndian.Uint64(info[48:]), uint64(binary.LittleEndian.Uint32(info[68:]))}, nil
}

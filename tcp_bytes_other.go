//go:build !darwin && !linux && !windows

package main

import "errors"

func socketTCPBytes(fd uintptr) (tcpBytes, error) {
	return tcpBytes{}, errors.ErrUnsupported
}

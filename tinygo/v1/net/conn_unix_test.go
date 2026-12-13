//go:build unix && !wasip1 && !wasi

package net_test

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	v1net "github.com/refraction-networking/watm/tinygo/v1/net"
)

// While the socket is full, Write must wait for it to become writable instead
// of retrying at once, which would keep a CPU busy until the deadline.
func TestTCPConn_WriteWaitsWhileFull(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()
	// Small buffers, and conn1 never reads, so the socket stays full.
	if err := conn1.SetReadBuffer(4096); err != nil {
		t.Fatal(err)
	}
	if err := conn2.SetWriteBuffer(4096); err != nil {
		t.Fatal(err)
	}

	var tcpConn2 *v1net.TCPConn
	rawConn2, err := conn2.SyscallConn()
	if err != nil {
		t.Fatal(err)
	} else if err := rawConn2.Control(func(fd uintptr) {
		tcpConn2 = v1net.RebuildTCPConn(int32(fd))
	}); err != nil {
		t.Fatal(err)
	}
	if err := tcpConn2.SetNonBlock(true); err != nil {
		t.Fatal(err)
	}
	if err := tcpConn2.SetWriteDeadline(time.Now().Add(500 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	msg := make([]byte, 4<<20)
	cpuBefore := cpuTime(t)
	start := time.Now()
	n, err := tcpConn2.Write(msg)
	elapsed := time.Since(start)
	cpu := cpuTime(t) - cpuBefore

	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("Write returned %d, %v; want os.ErrDeadlineExceeded", n, err)
	}
	if cpu > elapsed/2 {
		t.Fatalf("Write used %v of CPU time in %v while the socket was full", cpu, elapsed)
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

// cpuTime returns the user and system CPU time used by this process so far.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatal(err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

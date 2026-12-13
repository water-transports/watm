//go:build !wasip1 && !wasi

package net_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"runtime"
	"syscall"
	"testing"
	"time"

	v1net "github.com/refraction-networking/watm/tinygo/v1/net"
)

func tcpConnPair() (*net.TCPConn, *net.TCPConn, error) {
	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return nil, nil, err
	}

	dialConn, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		return nil, nil, err
	}

	acceptConn, err := l.Accept()
	if err != nil {
		return nil, nil, err
	}

	return dialConn.(*net.TCPConn), acceptConn.(*net.TCPConn), nil
}

func TestTCPConn_Read(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()

	var msgWr = []byte("hello")
	var bufRd = make([]byte, 16)

	if _, err := conn1.Write(msgWr); err != nil {
		t.Fatal(err)
	}

	// rebuild conn2 as a *TCPConn
	var tcpConn2 *v1net.TCPConn

	// expose conn2's fd
	rawConn2, err := conn2.SyscallConn()
	if err != nil {
		t.Fatal(err)
	} else if err := rawConn2.Control(func(fd uintptr) {
		tcpConn2 = v1net.RebuildTCPConn(int32(fd))
	}); err != nil {
		t.Fatal(err)
	}
	// conn2's fd is non-blocking, so Read can run before the write lands.
	// With a deadline set, Read retries EAGAIN until data or EOF arrives.
	if err := tcpConn2.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	n, err := tcpConn2.Read(bufRd)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(bufRd[:n], msgWr) {
		t.Fatalf("read: expected %s, got %s", msgWr, bufRd[:n])
	}

	// close the peer connection and read again
	conn1.Close()
	if _, err := tcpConn2.Read(bufRd); !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("read after peer-close: expected io.EOF or syscall.ECONNRESET, got %v", err)
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

func TestTCPConn_Write(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()

	var msgWr = []byte("hello")
	var bufRd = make([]byte, 16)

	// rebuild conn1 as a *TCPConn
	var tcpConn1 *v1net.TCPConn

	// expose conn1's fd
	rawConn1, err := conn1.SyscallConn()
	if err != nil {
		t.Fatal(err)
	} else if err := rawConn1.Control(func(fd uintptr) {
		tcpConn1 = v1net.RebuildTCPConn(int32(fd))
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := tcpConn1.Write(msgWr); err != nil {
		t.Fatal(err)
	}

	n, err := conn2.Read(bufRd)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(bufRd[:n], msgWr) {
		t.Fatalf("expected %s, got %s", msgWr, bufRd[:n])
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

func TestTCPConn_Close(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()

	// rebuild conn1 as a *TCPConn
	var tcpConn1 *v1net.TCPConn

	// expose conn1's fd
	rawConn1, err := conn1.SyscallConn()
	if err != nil {
		t.Fatal(err)
	} else if err := rawConn1.Control(func(fd uintptr) {
		tcpConn1 = v1net.RebuildTCPConn(int32(fd))
	}); err != nil {
		t.Fatal(err)
	}

	if err := tcpConn1.Close(); err != nil {
		t.Fatal(err)
	}

	// At this point, conn1 (and the rebuilt tcpConn1) should not be writable
	if _, err := conn1.Write([]byte("hello")); err == nil {
		t.Fatal("expected error, got nil")
	} else if _, err := tcpConn1.Write([]byte("hello")); err == nil {
		t.Fatal("expected error, got nil")
	}

	// Similarly, all tcpConn1, conn1 and conn2 should not be readable
	var bufRd = make([]byte, 16)
	if _, err := tcpConn1.Read(bufRd); err == nil {
		t.Fatal("expected error, got nil")
	} else if _, err := conn1.Read(bufRd); err == nil {
		t.Fatal("expected error, got nil")
	} else if _, err := conn2.Read(bufRd); !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("expected io.EOF or syscall.ECONNRESET, got %v", err)
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

func TestTCPConn_SetNonBlock(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()

	// rebuild conn1 as a *TCPConn
	var tcpConn1 *v1net.TCPConn

	// expose conn1's fd
	rawConn1, err := conn1.SyscallConn()
	if err != nil {
		t.Fatal(err)
	} else if err := rawConn1.Control(func(fd uintptr) {
		tcpConn1 = v1net.RebuildTCPConn(int32(fd))
	}); err != nil {
		t.Fatal(err)
	}

	if err := tcpConn1.SetNonBlock(true); err != nil {
		t.Fatal(err)
	}

	// since conn2 has not been written to, tcpConn1 should not be readable.
	if _, err := tcpConn1.Read(make([]byte, 16)); !errors.Is(err, syscall.EAGAIN) {
		t.Fatalf("expected %s, got %s", syscall.EAGAIN, err)
	}

	// write to conn2
	if _, err := conn2.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	// tcpConn1 is non-blocking: retry EAGAIN until the write crosses loopback.
	for deadline := time.Now().Add(5 * time.Second); ; {
		_, err := tcpConn1.Read(make([]byte, 16))
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EAGAIN) || time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

func TestTCPConn_SetReadDeadline(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()

	// rebuild conn1 as a *TCPConn
	var tcpConn1 *v1net.TCPConn

	// expose conn1's fd
	rawConn1, err := conn1.SyscallConn()
	if err != nil {
		t.Fatal(err)
	} else if err := rawConn1.Control(func(fd uintptr) {
		tcpConn1 = v1net.RebuildTCPConn(int32(fd))
	}); err != nil {
		t.Fatal(err)
	}

	// set read deadline to 10ms later
	timeStart := time.Now()
	if err := tcpConn1.SetReadDeadline(timeStart.Add(10 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	// since conn2 has not been written to, tcpConn1 should not be readable.
	if _, err := tcpConn1.Read(make([]byte, 16)); !errors.Is(err, syscall.EAGAIN) {
		t.Fatalf("expected %s, got %s", syscall.EAGAIN, err)
	}
	if time.Since(timeStart) < 10*time.Millisecond {
		t.Fatalf("expected read to block for at least 10ms, but it only blocked for %s", time.Since(timeStart))
	}

	// write to conn2
	if _, err := conn2.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	// now tcpConn1 should be readable
	if err := tcpConn1.SetReadDeadline(time.Now().Add(10 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	if _, err := tcpConn1.Read(make([]byte, 16)); err != nil {
		t.Fatal(err)
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

// A write larger than the socket send buffer makes partial progress and then
// hits EAGAIN on the non-blocking fd. Write must resume after the bytes already
// sent, not resend the buffer from the start.
func TestTCPConn_WritePartialProgress(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()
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
	// The partial-write path only exists on a non-blocking fd; set it rather than
	// rely on the Go runtime having done so.
	if err := tcpConn2.SetNonBlock(true); err != nil {
		t.Fatal(err)
	}

	// Non-repeating data: a periodic pattern would hide resent bytes whenever a
	// partial write lands on a multiple of the period.
	msg := make([]byte, 4<<20)
	rand.New(rand.NewSource(1)).Read(msg)

	got := make(chan []byte, 1)
	go func() {
		var buf bytes.Buffer
		chunk := make([]byte, 1024)
		for buf.Len() < len(msg) {
			time.Sleep(50 * time.Microsecond) // drain slowly so the sender hits EAGAIN
			n, err := conn1.Read(chunk)
			buf.Write(chunk[:n])
			if err != nil {
				break
			}
		}
		got <- buf.Bytes()
	}()

	// Write runs on its own goroutine so a regression fails the test rather than
	// hanging it: resent bytes let the reader stop early, leaving Write retrying
	// EAGAIN with nothing draining the socket.
	written := make(chan error, 1)
	go func() {
		n, err := tcpConn2.Write(msg)
		if err == nil && n != len(msg) {
			err = fmt.Errorf("Write returned %d, want %d", n, len(msg))
		}
		written <- err
	}()

	select {
	case b := <-got:
		if !bytes.Equal(b, msg) {
			t.Fatalf("peer received %d bytes that differ from the %d sent", len(b), len(msg))
		}
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for the peer to receive the message")
	}
	select {
	case err := <-written:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Write did not return after the peer received the message")
	}
}

func TestTCPConn_ReadWriteAllocs(t *testing.T) {
	conn1, conn2, err := tcpConnPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn1.Close()
	defer conn2.Close()

	var tcpConn1, tcpConn2 *v1net.TCPConn
	for _, c := range []struct {
		conn *net.TCPConn
		dst  **v1net.TCPConn
	}{{conn1, &tcpConn1}, {conn2, &tcpConn2}} {
		rawConn, err := c.conn.SyscallConn()
		if err != nil {
			t.Fatal(err)
		} else if err := rawConn.Control(func(fd uintptr) {
			*c.dst = v1net.RebuildTCPConn(int32(fd))
		}); err != nil {
			t.Fatal(err)
		}
		// Blocking mode, so each Read waits for the preceding Write.
		if err := (*c.dst).SetNonBlock(false); err != nil {
			t.Fatal(err)
		}
	}

	msg := []byte("hello")
	buf := make([]byte, len(msg))
	var ioErr error
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := tcpConn1.Write(msg); err != nil {
			ioErr = err
		}
		if _, err := io.ReadFull(tcpConn2, buf); err != nil {
			ioErr = err
		}
	})
	if ioErr != nil {
		t.Fatal(ioErr)
	}
	if allocs != 0 {
		t.Fatalf("Write and Read allocated %v times per call, want 0", allocs)
	}

	runtime.KeepAlive(conn1)
	runtime.KeepAlive(conn2)
}

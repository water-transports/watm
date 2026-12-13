//go:build !wasip1 && !wasi

package net

import "testing"

// poll_oneoff writes events only for the subscriptions that triggered, in any
// order, so pollErrors must match them to fds by userdata.
func TestPollErrors(t *testing.T) {
	const errBadf = 8 // WASI's EBADF

	fds := []pollFd{{fd: 3}, {fd: 4}, {fd: 5}}
	evts := []event{
		{userdata: clockUserdata},
		{userdata: 2, error: errBadf},
		{userdata: 0},
	}
	if got := pollErrors(fds, evts); got != errBadf {
		t.Errorf("pollErrors returned %d, want %d", got, errBadf)
	}
	for i, want := range []uint16{0, 0, errBadf} {
		if fds[i].revents != want {
			t.Errorf("fds[%d].revents = %d, want %d", i, fds[i].revents, want)
		}
	}
}

// _poll must also take more subscriptions than its reused buffers hold.
func TestPollManyFds(t *testing.T) {
	fds := make([]pollFd, 200)
	for i := range fds {
		fds[i] = pollFd{fd: uintptr(i + 3), events: EventFdRead}
	}
	if _, err := _poll(fds, 0); err != nil {
		t.Fatal(err)
	}
}

package toxics

import "time"

// The TimeoutToxic stops any data from flowing through,
// and will close the connection after a timeout.
// If the timeout is set to 0, then the connection will not be closed.
type TimeoutToxic struct {
	// Times in milliseconds
	Timeout int64 `json:"timeout"`
}

func (t *TimeoutToxic) Pipe(stub *ToxicStub) {
	// The timer is created once so that incoming data does not restart it.
	// A nil channel never fires, which keeps the connection open for timeout 0.
	var expired <-chan time.Time
	if t.Timeout > 0 {
		expired = time.After(time.Duration(t.Timeout) * time.Millisecond)
	}

	for {
		select {
		case <-expired:
			stub.Close()
			return
		case <-stub.Interrupt:
			return
		case c := <-stub.Input:
			if c == nil {
				stub.Close()
				return
			}
			// Drop the data on the ground.
		}
	}
}

func (t *TimeoutToxic) Cleanup(stub *ToxicStub) {
	stub.Close()
}

func init() {
	Register("timeout", new(TimeoutToxic))
}

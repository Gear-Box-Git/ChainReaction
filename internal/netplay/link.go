package netplay

import (
	"bufio"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// outboxSize is far more than a healthy peer ever leaves unread.
const outboxSize = 64

// link carries messages over one connection. Any goroutine may send, and
// sending never blocks; a single goroutine receives, and must call drain when
// it is finished with the link.
type link struct {
	conn   net.Conn
	in     *bufio.Reader
	timing timing

	mu      sync.Mutex
	outbox  chan []byte
	closing bool // outbox is closed
}

// newLink takes ownership of conn. The writer goroutine it starts is counted
// in work.
func newLink(conn net.Conn, t timing, work *sync.WaitGroup) *link {
	l := &link{
		conn:   conn,
		in:     bufio.NewReaderSize(conn, maxMessage),
		timing: t,
		outbox: make(chan []byte, outboxSize),
	}
	work.Go(l.write)
	return l
}

// send queues a message. A peer that has let the outbox fill up is as good as
// gone, so the connection is dropped rather than the caller held up.
func (l *link) send(m message) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return
	}
	select {
	case l.outbox <- encode(m):
	default:
		l.closeOutbox()
		l.conn.Close()
	}
}

// finish sends a last message and closes the link once it is delivered, or
// after the linger time at the latest.
func (l *link) finish(m message) {
	l.send(m)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return
	}
	l.closeOutbox()
	l.conn.SetReadDeadline(time.Now().Add(l.timing.linger))
}

// drop closes the connection at once, abandoning undelivered messages.
func (l *link) drop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closing {
		l.closeOutbox()
	}
	l.conn.Close()
}

func (l *link) closeOutbox() {
	l.closing = true
	close(l.outbox)
}

// receive waits up to limit for the next message. It returns a protocolError
// if the peer sent nonsense and any other error if the connection failed.
func (l *link) receive(limit time.Duration) (message, error) {
	l.mu.Lock()
	if !l.closing { // otherwise the linger deadline stands
		l.conn.SetReadDeadline(time.Now().Add(limit))
	}
	l.mu.Unlock()

	line, err := l.in.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return message{}, protocolError("oversize message")
	}
	if err != nil {
		return message{}, err
	}
	return decode(line)
}

// drain waits for a finished link to close. Closing a socket that still has
// unread input resets the connection, which can destroy the last message before
// the peer has read it; so the peer gets to close first.
func (l *link) drain() {
	io.Copy(io.Discard, l.conn)
	l.drop()
}

// write sends queued messages, and pings so that the peer can tell a quiet link
// from a dead one. Pings wait for the first message because that one has to
// open the handshake.
func (l *link) write() {
	ticker := time.NewTicker(l.timing.beat)
	defer ticker.Stop()
	var beat <-chan time.Time
	for {
		var data []byte
		select {
		case next, open := <-l.outbox:
			if !open {
				if c, ok := l.conn.(interface{ CloseWrite() error }); ok {
					c.CloseWrite()
				}
				return
			}
			data = next
			beat = ticker.C
		case <-beat:
			data = encode(message{Type: msgPing})
		}
		l.conn.SetWriteDeadline(time.Now().Add(l.timing.silence))
		if _, err := l.conn.Write(data); err != nil {
			l.conn.Close() // wakes the receiver, which reports the loss
			return
		}
	}
}

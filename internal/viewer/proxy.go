package viewer

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"syscall"
)

const cookieName = "MIT-MAGIC-COOKIE-1"

func pad(n int) int { return (n + 3) &^ 3 }

// hello reads what a program says first. Its key doesn't matter: the kernel tells who it is.
func hello(c io.Reader) (binary.ByteOrder, error) {
	head := make([]byte, 12)
	if _, err := io.ReadFull(c, head); err != nil {
		return nil, err
	}
	var order binary.ByteOrder
	switch head[0] {
	case 'l':
		order = binary.LittleEndian
	case 'B':
		order = binary.BigEndian
	default:
		return nil, errors.New("this isn't an X program")
	}
	_, err := io.CopyN(io.Discard, c, int64(pad(int(order.Uint16(head[6:])))+pad(int(order.Uint16(head[8:])))))
	return order, err
}

// greet says it to the screen, with the right key.
func greet(c io.Writer, order binary.ByteOrder, cookie []byte) error {
	b := make([]byte, 12, 64)
	b[0] = 'l'
	if order == binary.BigEndian {
		b[0] = 'B'
	}
	order.PutUint16(b[2:], 11)
	order.PutUint16(b[6:], uint16(len(cookieName)))
	order.PutUint16(b[8:], uint16(len(cookie)))
	b = append(b, cookieName...)
	b = append(b, make([]byte, pad(len(cookieName))-len(cookieName))...)
	b = append(b, cookie...)
	b = append(b, make([]byte, pad(len(cookie))-len(cookie))...)
	_, err := c.Write(b)
	return err
}

// welcome reads the answer of the screen.
func welcome(c io.Reader, order binary.ByteOrder) ([]byte, error) {
	head := make([]byte, 8)
	if _, err := io.ReadFull(c, head); err != nil {
		return nil, err
	}
	b := make([]byte, 8+4*int(order.Uint16(head[6:])))
	copy(b, head)
	_, err := io.ReadFull(c, b[8:])
	return b, err
}

// refuse is an answer that programs print.
func refuse(c io.Writer, order binary.ByteOrder, why string) {
	why = why[:min(len(why), 250)]
	b := make([]byte, 8+pad(len(why)))
	b[1] = byte(len(why))
	order.PutUint16(b[2:], 11)
	order.PutUint16(b[6:], uint16(pad(len(why))/4))
	copy(b[8:], why)
	c.Write(b)
}

// pipe copies everything, also files that are passed along, such as shared memory.
func pipe(to, from *net.UnixConn) {
	buf, oob := make([]byte, 128<<10), make([]byte, syscall.CmsgSpace(4*64))
	for {
		n, on, _, _, err := from.ReadMsgUnix(buf, oob)
		if n > 0 {
			if on == 0 {
				_, err = to.Write(buf[:n])
			} else {
				err = pass(to, buf[:n], oob[:on])
			}
		}
		if err != nil || n == 0 {
			return
		}
	}
}

func pass(to *net.UnixConn, data, oob []byte) error {
	defer func() {
		list, _ := syscall.ParseSocketControlMessage(oob)
		for _, m := range list {
			fds, _ := syscall.ParseUnixRights(&m)
			for _, fd := range fds {
				syscall.Close(fd)
			}
		}
	}()
	n, _, err := to.WriteMsgUnix(data, oob, nil)
	if err == nil && n < len(data) {
		_, err = to.Write(data[n:])
	}
	return err
}

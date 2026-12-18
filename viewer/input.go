// SPDX-License-Identifier: GPL-2.0-or-later
package viewer

import (
	"errors"
	"time"

	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/viewer/keymap"
)

// The UI publishes complete input actions to a single network writer.

type input struct {
	keyCode, symbol uint32
	down            bool
	ticks           int
	ptr             bool
	move            bool // same button mask as the pointer event before it
	mask            uint16
	x, y            int
	f               func(*rfb.Client) error
	settle          time.Duration // pasteboard ownership must change before the following V
}

// maxQueue is how many messages may wait for a stalled network before the
// session fails. Moves coalesce, so only presses, keys and the like count.
const maxQueue = 1024

// ErrStalled ends a session whose input cannot be sent.
var ErrStalled = errors.New("the network stalled: input could not be sent")

// The writer and the UI share this bounded ring under Session.mu. Only
// the newest unsent motion can be replaced. Button transitions, keystrokes
// and pasteboard updates always retain their positions in the stream.
type inputQueue struct {
	slots       []input
	head, count int
}

func (q *inputQueue) at(i int) *input {
	return &q.slots[(q.head+i)%len(q.slots)]
}

func (q *inputQueue) push(in input) bool {
	if in.move && q.count > 0 {
		last := q.at(q.count - 1)
		if last.move && last.mask == in.mask {
			last.x, last.y = in.x, in.y
			return true
		}
	}
	if q.count == maxQueue {
		return false
	}
	if q.count == len(q.slots) {
		slots := make([]input, min(maxQueue, max(8, q.count*2)))
		n := copy(slots, q.slots[q.head:])
		copy(slots[n:], q.slots[:q.head])
		q.slots, q.head = slots, 0
	}
	*q.at(q.count) = in
	q.count++
	return true
}

func (q *inputQueue) pop() (input, bool) {
	if q.count == 0 {
		return input{}, false
	}
	in := q.slots[q.head]
	q.slots[q.head] = input{}
	q.head = (q.head + 1) % len(q.slots)
	q.count--
	return in, true
}

func (s *Session) send(in input) {
	s.mu.Lock()
	wake := s.queue.count == 0
	ok := s.queue.push(in)
	s.mu.Unlock()
	if !ok {
		s.fail(ErrStalled)
		return
	}
	if wake {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

func (i input) dispatch(peer *rfb.Client) error {
	switch {
	case i.ptr:
		return peer.PointerEvent(i.mask, i.x, i.y)
	case i.ticks != 0:
		return peer.WheelBurst(i.mask, i.x, i.y, i.ticks)
	case i.symbol != 0:
		return peer.KeyEventCode(i.keyCode, i.symbol, i.down)
	case i.f != nil:
		return i.f(peer)
	default:
		return nil
	}
}
func (s *Session) nextInput() (input, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queue.pop()
}
func (s *Session) writer() {
	peer := s.client.Load()
	for {
		select {
		case <-s.done:
			return
		default:
		}
		item, ok := s.nextInput()
		if !ok {
			select {
			case <-s.done:
				return
			case <-s.wake:
				continue
			}
		}
		if err := item.dispatch(peer); err != nil {
			s.fail(err)
			return
		}
		if item.settle != 0 {
			select {
			case <-s.done:
				return
			case <-time.After(item.settle):
			}
		}
	}
}

// macOS Screen Sharing interprets the X11 Meta symbols as Option.
// Translate only at the wire boundary, after local shortcut handling.
func macModifier(symbol uint32) uint32 {
	switch symbol {
	case keymap.XK_Alt_L:
		return keymap.XK_Meta_L
	case keymap.XK_Alt_R:
		return keymap.XK_Meta_R
	}
	return symbol
}
func (s *Session) Key(code, symbol uint32, pressed bool) {
	symbol = macModifier(symbol)
	if symbol != 0 {
		s.send(input{symbol: symbol, down: pressed, keyCode: code})
	}
}
func (s *Session) Pointer(buttons uint16, x, y int) {
	event := input{ptr: true, x: x, y: y, mask: buttons}
	event.move = buttons == s.ptrMask
	s.ptrMask = buttons
	s.send(event)
}
func (s *Session) ScrollBurst(buttons uint16, x, y, ticks int) {
	if ticks != 0 {
		s.send(input{ticks: ticks, x: x, y: y, mask: buttons})
	}
}

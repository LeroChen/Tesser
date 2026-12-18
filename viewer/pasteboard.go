// SPDX-License-Identifier: GPL-2.0-or-later
package viewer

import (
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/apple"
)

// PreparePaste sends a fresh copy even if a previous exchange had the same
// text. Transmission completes at the socket, before the Mac applies the change.
// Keep the paste keystroke in order on the writer without blocking the UI.
func (s *Session) PreparePaste(value, markup string, png []byte) {
	s.clip = value
	s.send(input{settle: 65 * time.Millisecond, f: func(c *rfb.Client) error {
		if markup != "" {
			return c.ClipboardHTML(value, markup)
		}
		if len(png) > 0 {
			return c.ClipboardPNG(png)
		}
		return c.ClipboardText(value)
	}})
}

func (s *Session) PullPasteboard(id uint32) {
	s.send(input{f: func(c *rfb.Client) error { return c.PullPasteboard(id) }})
}

func (s *Session) Pasteboard(id uint32, item apple.Selection) {
	s.post(func() {
		s.clip = item.Text
		if s.OnPasteboard != nil {
			s.OnPasteboard(id, item)
		}
	})
}

func (s *Session) ClipboardPNG(data []byte) {
	s.post(func() {
		s.clip = ""
		if s.OnClipboardPNG != nil {
			s.OnClipboardPNG(data)
		}
	})
}

func (s *Session) Clipboard(text string) {
	s.post(func() {
		s.clip = text
		if publish := s.OnClipboard; publish != nil {
			publish(text)
		}
	})
}

func (s *Session) ClipboardAnnounced(available bool) {
	s.post(func() {
		s.clip = ""
		if s.OnClipboardAnnounced != nil {
			s.OnClipboardAnnounced(available)
		}
	})
}

// FileChannel exposes just the operations needed by the clipboard worker.
func (s *Session) FileChannel() fileclip.Channel {
	peer := s.client.Load()
	if peer == nil || !peer.FileCopyAvailable() {
		return nil
	}
	return peer
}

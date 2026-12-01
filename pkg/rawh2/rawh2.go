/*
 * Copyright 2026 The Trickster Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// Package rawh2 is an HTTP/2 client that writes the frames it is told to, valid or not, and
// reports what the peer did about them. It uses the framing and header compression of
// golang.org/x/net and nothing else of that package's client, whose whole purpose is to never
// send what these tests need to send.
package rawh2

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

const (
	none = 0
	// Preface is what a client sends first on an HTTP/2 connection.
	Preface = http2.ClientPreface

	headerTableSize = 4096
	// lastWord is how long the peer's answer is waited for after a write to it has failed
	lastWord     = 300 * time.Millisecond
	settingLen   = 6
	statusField  = ":status"
	pseudoPrefix = ":"
	fieldSep     = ":"
	afterPrefix  = 1
	pingPayload  = "mecone!!"
)

// Frame is one frame to write: its header as given and its payload byte for byte.
type Frame struct {
	Type    http2.FrameType
	Flags   http2.Flags
	Stream  uint32
	Payload []byte
	// Pause is how long to stall after writing the frame.
	Pause time.Duration
}

// Stream is what came back on one stream.
type Stream struct {
	Status  int
	Header  http.Header
	Trailer http.Header
	Body    []byte
	// Reset is the error code of the RST_STREAM that ended the stream, when one did.
	Reset *http2.ErrCode
	// Ended is whether the peer finished the stream, with a response or a reset.
	Ended bool
}

// Result is everything the peer did on one connection.
type Result struct {
	Streams map[uint32]*Stream
	// GoAway is the error code of the GOAWAY the peer sent, when it sent one.
	GoAway *http2.ErrCode
	// SettingsAcked and PingAcked say whether the peer acknowledged the client's SETTINGS, and a
	// PING carrying PingPayload. Pushed is whether it sent a PUSH_PROMISE.
	SettingsAcked bool
	PingAcked     bool
	Pushed        bool
	// Closed is whether the peer closed the connection.
	Closed bool
}

// PingPayload is the eight bytes a scripted PING should carry for its acknowledgment to be noticed.
func PingPayload() []byte {
	return []byte(pingPayload)
}

// EncodeFields compresses field lines, each "name: value", exactly as written: nothing is
// lowercased, reordered or checked, since writing what a correct client would not is the point.
func EncodeFields(lines []string) []byte {
	var buf bytes.Buffer
	enc := hpack.NewEncoder(&buf)
	for _, line := range lines {
		name, value := SplitField(line)
		// writing to a buffer cannot fail
		_ = enc.WriteField(hpack.HeaderField{Name: name, Value: value})
	}
	return buf.Bytes()
}

// SplitField splits "name: value", leaving the colon a pseudo-header field's name starts with.
func SplitField(line string) (name, value string) {
	prefix := ""
	if strings.HasPrefix(line, pseudoPrefix) {
		prefix, line = pseudoPrefix, line[afterPrefix:]
	}
	name, value, _ = strings.Cut(line, fieldSep)
	return prefix + strings.TrimSpace(name), strings.TrimSpace(value)
}

// Do writes preface, which is the client preface and its SETTINGS unless a test replaces it, then
// each frame, and reads what the peer sends until every stream in await has ended, the peer ends
// the connection, or ctx is done. Running out of time is not an error: it is how a peer that
// ignores what it was sent is told apart from one that answers.
func Do(ctx context.Context, conn net.Conn, preface []byte, frames []Frame, await []uint32) (Result, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	res := Result{Streams: make(map[uint32]*Stream)}
	fr := http2.NewFramer(conn, conn)
	// what is written may be anything; what is read is decoded strictly, header blocks included
	fr.AllowIllegalWrites = true
	fr.ReadMetaHeaders = hpack.NewDecoder(headerTableSize, nil)
	if _, err := conn.Write(preface); err != nil {
		return res, err
	}
	// the peer is read while the frames are written: one that objects part way through may stop
	// reading, and what it said first has to be heard
	c := &conversation{fr: fr, res: &res, await: await}
	heard := make(chan struct{})
	go func() {
		defer close(heard)
		c.read()
	}()
	err := c.write(ctx, frames)
	if err != nil {
		// nothing more will be asked of the peer, so it gets a moment to have said why and no longer
		_ = conn.SetReadDeadline(time.Now().Add(lastWord))
	}
	<-heard
	if err != nil && !res.told() {
		return res, err
	}
	return res, nil
}

// told reports whether the peer made its answer known: a write that failed after that failed
// because the peer had already ended things, which is the answer and not an error.
func (r *Result) told() bool {
	return r.Closed || r.GoAway != nil || len(r.Streams) > none
}

// write sends each frame in turn. The lock is shared with the acknowledgments the reader sends.
func (c *conversation) write(ctx context.Context, frames []Frame) error {
	for _, f := range frames {
		c.mu.Lock()
		err := c.fr.WriteRawFrame(f.Type, f.Flags, f.Stream, f.Payload)
		c.mu.Unlock()
		if err != nil {
			return err
		}
		if !pause(ctx, f.Pause) {
			return ctx.Err()
		}
	}
	return nil
}

func pause(ctx context.Context, d time.Duration) bool {
	if d <= none {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// conversation reads the peer's side of a connection into a Result.
type conversation struct {
	fr    *http2.Framer
	res   *Result
	await []uint32
	// mu serializes writes, which come from the script and from the reader's acknowledgments
	mu sync.Mutex
}

// ackSettings and giveBack are the two things the reader writes.
func (c *conversation) ackSettings() {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.fr.WriteSettingsAck()
}

func (c *conversation) giveBack(stream, n uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.fr.WriteWindowUpdate(stream, n)
}

// read takes frames until there is nothing left to wait for, or nothing more arrives.
func (c *conversation) read() {
	for !c.done() {
		f, err := c.fr.ReadFrame()
		if err != nil {
			// running out of time means the peer said nothing more; anything else means it hung
			// up, or answered with something that is not HTTP/2, and either way it is gone
			c.res.Closed = !timedOut(err)
			return
		}
		c.take(f)
	}
}

func timedOut(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// done reports whether the peer has ended the connection, or every awaited stream has ended.
// With no stream to wait for, reading goes on until the peer ends the connection or time runs out.
func (c *conversation) done() bool {
	if c.res.GoAway != nil {
		return true
	}
	if len(c.await) == none {
		return false
	}
	for _, id := range c.await {
		if s := c.res.Streams[id]; s == nil || !s.Ended {
			return false
		}
	}
	return true
}

func (c *conversation) stream(id uint32) *Stream {
	s := c.res.Streams[id]
	if s == nil {
		s = &Stream{}
		c.res.Streams[id] = s
	}
	return s
}

func (c *conversation) take(f http2.Frame) {
	switch f := f.(type) {
	case *http2.MetaHeadersFrame:
		c.headers(f)
	case *http2.DataFrame:
		c.data(f)
	case *http2.RSTStreamFrame:
		s := c.stream(f.StreamID)
		s.Reset, s.Ended = &f.ErrCode, true
	case *http2.GoAwayFrame:
		c.res.GoAway = &f.ErrCode
	default:
		c.control(f)
	}
}

// control handles the frames that are about the connection rather than a response.
func (c *conversation) control(f http2.Frame) {
	switch f := f.(type) {
	case *http2.SettingsFrame:
		if f.IsAck() {
			c.res.SettingsAcked = true
			return
		}
		c.ackSettings()
	case *http2.PingFrame:
		if f.IsAck() && string(f.Data[:]) == pingPayload {
			c.res.PingAcked = true
		}
	case *http2.PushPromiseFrame:
		c.res.Pushed = true
	default:
	}
}

func (c *conversation) headers(f *http2.MetaHeadersFrame) {
	s := c.stream(f.StreamID)
	h := make(http.Header)
	status := none
	for _, field := range f.Fields {
		if field.Name == statusField {
			status, _ = strconv.Atoi(field.Value)
			continue
		}
		h.Add(field.Name, field.Value)
	}
	switch {
	case status >= http.StatusOK && s.Status == none:
		s.Status, s.Header = status, h
	case status == none:
		s.Trailer = h
	default:
		// an interim response; the final one is still to come
	}
	s.Ended = s.Ended || f.StreamEnded()
}

func (c *conversation) data(f *http2.DataFrame) {
	s := c.stream(f.StreamID)
	s.Body = append(s.Body, f.Data()...)
	s.Ended = s.Ended || f.StreamEnded()
	// a frame's length is what the peer spent of the flow-control window, padding included
	used := f.Header().Length
	if used == none {
		return
	}
	// give back what was just used, on the connection and on a stream that has more to come
	c.giveBack(none, used)
	if !s.Ended {
		c.giveBack(f.StreamID, used)
	}
}

// Describe says, for a stream that never got a response, what happened instead.
func (r Result) Describe(id uint32) error {
	switch s := r.Streams[id]; {
	case s != nil && s.Reset != nil:
		return fmt.Errorf("the stream was reset with %s", s.Reset)
	case r.GoAway != nil:
		return fmt.Errorf("the connection was ended with GOAWAY %s", r.GoAway)
	case r.Closed:
		return errors.New("the connection was closed with no response")
	default:
		return errors.New("no response arrived")
	}
}

// Settings builds the payload of a SETTINGS frame from identifier and value pairs.
func Settings(pairs ...http2.Setting) []byte {
	out := make([]byte, none, len(pairs)*settingLen)
	for _, p := range pairs {
		out = binary.BigEndian.AppendUint16(out, uint16(p.ID))
		out = binary.BigEndian.AppendUint32(out, p.Val)
	}
	return out
}

// Uint32 is the payload of a frame that carries one number, such as WINDOW_UPDATE or RST_STREAM.
func Uint32(v uint32) []byte {
	return binary.BigEndian.AppendUint32(nil, v)
}

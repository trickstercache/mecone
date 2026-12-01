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

// Package rawh3 is an HTTP/3 client that sends requests whose field lines are written exactly as
// given, valid or not, and reports what the peer did with each. It uses QUIC and QPACK from
// quic-go and nothing of that module's HTTP/3 client, which cannot send a malformed request.
package rawh3

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/quic-go/qpack"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/quicvarint"
)

const (
	none = 0
	alpn = "h3"

	frameData     = 0x0
	frameHeaders  = 0x1
	frameSettings = 0x4
	// streamControl is the type a control stream announces itself with
	streamControl = 0x0
	// noError closes the connection when the client is done with it
	noError = 0x100
	// maxFrame bounds one frame of a response
	maxFrame = 16 << 20

	statusField  = ":status"
	pseudoPrefix = ":"
	fieldSep     = ":"
	afterPrefix  = 1
)

// Part is one frame of a request: a section of field lines, or content.
type Part struct {
	// Fields are field lines, each "name: value", compressed in the order and spelling written.
	Fields []string
	// Data is sent as a DATA frame when the part has no fields.
	Data []byte
}

// Request is one request, sent on a stream of its own as the frames its parts describe.
type Request struct {
	Parts []Part
}

// Reply is what came back on one request's stream.
type Reply struct {
	Status  int
	Header  http.Header
	Trailer http.Header
	Body    []byte
	// Reset is the error code the peer reset the stream with, when it did.
	Reset *uint64
}

// Result is what the peer did with every request on one connection.
type Result struct {
	Replies []Reply
	// ConnError is the error code the peer closed the connection with, when it did.
	ConnError *uint64
	// Closed is whether the peer ended the connection, with or without a code.
	Closed bool
}

// Do connects to addr, sends each request on its own stream, and reads the replies until each
// stream has ended or ctx is done.
func Do(ctx context.Context, addr string, tlsConf *tls.Config, requests []Request) (Result, error) {
	cfg := tlsConf.Clone()
	cfg.NextProtos = []string{alpn}
	conn, err := quic.DialAddr(ctx, addr, cfg, nil)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = conn.CloseWithError(noError, "") }()
	if err := openControl(conn); err != nil {
		return Result{}, err
	}
	go drain(ctx, conn)
	res := Result{Replies: make([]Reply, len(requests))}
	var wg sync.WaitGroup
	for i, req := range requests {
		wg.Go(func() { res.Replies[i] = exchange(ctx, conn, req) })
	}
	wg.Wait()
	res.note(context.Cause(conn.Context()))
	return res, nil
}

// openControl opens the control stream every HTTP/3 endpoint must, with empty SETTINGS on it.
func openControl(conn *quic.Conn) error {
	control, err := conn.OpenUniStream()
	if err != nil {
		return err
	}
	_, err = control.Write([]byte{streamControl, frameSettings, none})
	return err
}

// drain reads and discards the streams the peer opens, so that none of them ever blocks it.
func drain(ctx context.Context, conn *quic.Conn) {
	for {
		str, err := conn.AcceptUniStream(ctx)
		if err != nil {
			return
		}
		go func() { _, _ = io.Copy(io.Discard, str) }()
	}
}

// note records how the connection ended, if the peer ended it.
func (r *Result) note(cause error) {
	var app *quic.ApplicationError
	if errors.As(cause, &app) && app.Remote {
		code := uint64(app.ErrorCode)
		r.ConnError, r.Closed = &code, true
		return
	}
	var transport *quic.TransportError
	var idle *quic.IdleTimeoutError
	r.Closed = errors.As(cause, &transport) || errors.As(cause, &idle)
}

// exchange sends one request on a new stream and reads what comes back on it.
func exchange(ctx context.Context, conn *quic.Conn, req Request) Reply {
	str, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return Reply{}
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = str.SetDeadline(deadline)
	}
	for _, part := range req.Parts {
		if _, err := str.Write(frame(part)); err != nil {
			break
		}
	}
	_ = str.Close()
	return read(str)
}

// frame encodes one part as the HTTP/3 frame it describes.
func frame(p Part) []byte {
	kind, payload := uint64(frameData), p.Data
	if len(p.Fields) > none {
		kind, payload = frameHeaders, EncodeFields(p.Fields)
	}
	out := quicvarint.Append(nil, kind)
	out = quicvarint.Append(out, uint64(len(payload)))
	return append(out, payload...)
}

// EncodeFields compresses field lines exactly as written: nothing is lowercased or checked.
func EncodeFields(lines []string) []byte {
	var buf bytes.Buffer
	enc := qpack.NewEncoder(&buf)
	for _, line := range lines {
		name, value := splitField(line)
		// writing to a buffer cannot fail
		_ = enc.WriteField(qpack.HeaderField{Name: name, Value: value})
	}
	return buf.Bytes()
}

func splitField(line string) (name, value string) {
	prefix := ""
	if strings.HasPrefix(line, pseudoPrefix) {
		prefix, line = pseudoPrefix, line[afterPrefix:]
	}
	name, value, _ = strings.Cut(line, fieldSep)
	return prefix + strings.TrimSpace(name), strings.TrimSpace(value)
}

// read takes frames from a stream until it ends, is reset, or stops making sense.
func read(str *quic.Stream) Reply {
	var rep Reply
	r := quicvarint.NewReader(str)
	for {
		kind, payload, err := readFrame(r)
		if err != nil {
			rep.noteReset(err)
			return rep
		}
		rep.take(kind, payload)
	}
}

func readFrame(r quicvarint.Reader) (kind uint64, payload []byte, err error) {
	if kind, err = quicvarint.Read(r); err != nil {
		return kind, nil, err
	}
	length, err := quicvarint.Read(r)
	if err != nil {
		return kind, nil, err
	}
	if length > maxFrame {
		return kind, nil, fmt.Errorf("a frame of %d bytes is more than a reply may hold", length)
	}
	payload = make([]byte, length)
	_, err = io.ReadFull(r, payload)
	return kind, payload, err
}

func (rep *Reply) noteReset(err error) {
	var reset *quic.StreamError
	if errors.As(err, &reset) && reset.Remote {
		code := uint64(reset.ErrorCode)
		rep.Reset = &code
	}
}

// take adds one frame to the reply: a field section is the response's header or its trailer,
// and anything that is neither that nor content is of no interest here.
func (rep *Reply) take(kind uint64, payload []byte) {
	switch kind {
	case frameData:
		rep.Body = append(rep.Body, payload...)
	case frameHeaders:
		rep.fields(payload)
	default:
	}
}

func (rep *Reply) fields(payload []byte) {
	h := make(http.Header)
	status := none
	next := qpack.NewDecoder().Decode(payload)
	for {
		field, err := next()
		if err != nil {
			break
		}
		if field.Name == statusField {
			status, _ = strconv.Atoi(field.Value)
			continue
		}
		h.Add(field.Name, field.Value)
	}
	switch {
	case status >= http.StatusOK && rep.Status == none:
		rep.Status, rep.Header = status, h
	case status == none:
		rep.Trailer = h
	default:
		// an interim response; the final one is still to come
	}
}

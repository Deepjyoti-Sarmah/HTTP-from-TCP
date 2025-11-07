// Package request
package request

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"

	"github.com/deepjyoti-sarmah/HTTPfromTCP/internal/headers"
)

type parseState string

const (
	StateInit    parseState = "init"
	StateHeaders parseState = "headers"
	StateDone    parseState = "done"
	StateError   parseState = "error"
)

type RequestLine struct {
	HTTPVersion   string
	RequestTarget string
	Method        string
}

type Request struct {
	RequestLine RequestLine
	Headers     *headers.Headers
	state       parseState
}

func newRequest() *Request {
	return &Request{
		state:   StateInit,
		Headers: headers.NewHeaders(),
	}
}

var (
	ErrorMalformedRequestLine   = fmt.Errorf("malformed request-line")
	ErrorUnsupportedHTTPVersion = fmt.Errorf("unsupported http version")
	ErrorRequestInErrorState    = fmt.Errorf("request in error state")
	SEPARATOR                   = []byte("\r\n")
)

func parseRequestLine(b []byte) (*RequestLine, int, error) {
	idx := bytes.Index(b, SEPARATOR)
	if idx == -1 {
		return nil, 0, nil
	}

	startLine := b[:idx]
	read := idx + len(SEPARATOR)

	parts := bytes.Split(startLine, []byte(" "))
	if len(parts) != 3 {
		return nil, 0, ErrorMalformedRequestLine
	}

	httpParts := bytes.Split(parts[2], []byte("/"))
	if len(httpParts) != 2 || string(httpParts[0]) != "HTTP" || string(httpParts[1]) != "1.1" {
		return nil, 0, ErrorMalformedRequestLine
	}

	rl := &RequestLine{
		Method:        string(parts[0]),
		RequestTarget: string(parts[1]),
		HTTPVersion:   string(httpParts[1]),
	}

	return rl, read, nil
}

func (r *Request) parse(data []byte) (int, error) {
	read := 0

outer:
	for {
		currentData := data[read:]
		slog.Info("Request parse", "currentData", string(currentData))

		switch r.state {
		case StateError:
			return 0, ErrorRequestInErrorState

		case StateInit:
			slog.Info("Request parse, state-init", "read", read)
			rl, n, err := parseRequestLine(currentData)
			if err != nil {
				r.state = StateError
				return 0, nil
			}

			if n == 0 {
				break outer
			}

			r.RequestLine = *rl
			read += n

			r.state = StateHeaders

		case StateHeaders:
			slog.Info("Request parse, State-Headers", "read", read)
			n, done, err := r.Headers.Parse(currentData)
			if err != nil {
				r.state = StateError
				return 0, err
			}

			if n == 0 {
				break outer
			}

			read += n

			if done {
				r.state = StateDone
			}

		case StateDone:
			break outer

		default:
			panic("somehow we have programmed poorly")
		}
	}

	slog.Info("Request parse -- return", "state", r.state, "read", read)
	return read, nil
}

func (r *Request) done() bool {
	return r.state == StateDone || r.state == StateError
}

func RequestFromReader(reader io.Reader) (*Request, error) {
	request := newRequest()

	// NOTE: buffer could get overrun... a header that exceeds 1k would do that
	// or the body
	buf := make([]byte, 1024)
	bufLen := 0
	for !request.done() {
		// TODO: What to do with error here?
		n, err := reader.Read(buf[bufLen:])
		if err != nil {
			return nil, err
		}

		bufLen += n
		readN, err := request.parse(buf[:bufLen])
		if err != nil {
			return nil, err
		}

		copy(buf, buf[readN:bufLen])
		bufLen -= readN

	}

	return request, nil
}

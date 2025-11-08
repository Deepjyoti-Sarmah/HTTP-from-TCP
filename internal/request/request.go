// Package request
package request

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"strconv"

	"github.com/deepjyoti-sarmah/HTTPfromTCP/internal/headers"
)

type parseState string

const (
	StateInit    parseState = "init"
	StateHeaders parseState = "headers"
	StateBody    parseState = "body"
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
	Body        string
}

func getInt(headers *headers.Headers, name string, defaultValue int) int {
	valueStr, exists := headers.Get(name)
	if !exists {
		return defaultValue
	}

	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return defaultValue
	}

	return value
}

func newRequest() *Request {
	return &Request{
		state:   StateInit,
		Headers: headers.NewHeaders(),
		Body:    "",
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

func (r *Request) hasBody() bool {
	// TODO: when doing chunk encording, update this method
	length := getInt(r.Headers, "content-length", 0)
	return length > 0
}

func (r *Request) parse(data []byte) (int, error) {
	read := 0

dance:
	for {
		currentData := data[read:]
		if len(currentData) == 0 {
			break dance
		}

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
				break dance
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
				break dance
			}

			read += n

			// Really.. I don't like this and this is why
			// in the real world we would not get an EOF after reading data
			// therefore we would nicely transition to body, which would
			// allow us to then transition to done, but I am doing the transition here
			if done {
				slog.Info("parse headers ending", "hasBody", r.hasBody())
				if r.hasBody() {
					r.state = StateBody
				} else {
					r.state = StateDone
				}
			}

		case StateBody:
			length := getInt(r.Headers, "content-length", 0)
			if length == 0 {
				// r.state = StateDone
				// break
				panic("chunked not implemented")
			}

			remaining := min(length-len(r.Body), len(currentData))
			r.Body += string(currentData[:remaining])
			read += remaining

			slog.Info("parse#StateBody", "remaining", remaining, "read", read, "body", r.Body)

			if len(r.Body) == length {
				r.state = StateDone
			}

		case StateDone:
			break dance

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

		slog.Info("RequestFromReader", "state", request.state)

		n, err := reader.Read(buf[bufLen:])
		// TODO: What to do with error here?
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

// Package eml parses RFC 5322 / MIME email messages (.eml) into structured
// metadata, text/HTML bodies, attachments, docir.Document IR, and Markdown.
// It uses only the core Go standard library allowlist so it remains
// zero-dependency and straightforward to port to Rust.
package eml

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"narak/internal/docir"
)

const (
	maxMIMEDepth        = 16
	maxMIMEParts        = 128
	maxDecodedBytes     = 32 << 20
	maxInlineImageBytes = 16 << 20
)

// ErrorKind classifies failures returned by Package eml.
type ErrorKind int

const (
	// KindRead means the source file could not be read.
	KindRead ErrorKind = iota + 1
	// KindEmpty means the message contained no usable headers, body, or attachments.
	KindEmpty
	// KindInvalidHeader means the header block could not be parsed.
	KindInvalidHeader
	// KindInvalidMIME means a MIME structure was malformed.
	KindInvalidMIME
	// KindLimitExceeded means a safety limit was exceeded.
	KindLimitExceeded
)

// String returns a short name for k.
func (k ErrorKind) String() string {
	switch k {
	case KindRead:
		return "read"
	case KindEmpty:
		return "empty"
	case KindInvalidHeader:
		return "invalid-header"
	case KindInvalidMIME:
		return "invalid-mime"
	case KindLimitExceeded:
		return "limit-exceeded"
	default:
		return "unknown"
	}
}

// Error is the typed error returned by Package eml.
type Error struct {
	Kind ErrorKind
	Path string
	Msg  string
	Err  error
}

func (e *Error) Error() string {
	prefix := "eml"
	if e.Path != "" {
		prefix = "eml " + e.Path
	}
	if e.Msg != "" && e.Err != nil {
		return fmt.Sprintf("%s (%s): %s: %v", prefix, e.Kind, e.Msg, e.Err)
	}
	if e.Msg != "" {
		return fmt.Sprintf("%s (%s): %s", prefix, e.Kind, e.Msg)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s (%s): %v", prefix, e.Kind, e.Err)
	}
	return fmt.Sprintf("%s (%s)", prefix, e.Kind)
}

func (e *Error) Unwrap() error { return e.Err }

// Is allows errors.Is(err, &eml.Error{Kind: ...}) matching by Kind.
func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) {
		return false
	}
	return t.Kind == e.Kind
}

// Header is a single unfolded RFC 5322 header field.
type Header struct {
	Name  string
	Value string
}

// Attachment represents a decoded MIME attachment or inline non-body part.
type Attachment struct {
	Filename    string
	ContentType string
	ContentID   string
	Inline      bool
	Size        int
	Data        []byte
}

// Message holds the parsed contents of an RFC 5322 / MIME email.
type Message struct {
	From        string
	To          string
	Cc          string
	Date        string
	Subject     string
	MessageID   string
	Headers     []Header
	TextBody    string
	HTMLBody    string
	Attachments []Attachment
	Embedded    []*Message
	Warnings    []string
}

func (m *Message) warn(format string, args ...string) {
	msg := format
	for _, a := range args {
		msg = strings.Replace(msg, "%s", a, 1)
	}
	m.Warnings = append(m.Warnings, "eml: "+msg)
}

func (m *Message) isEmpty() bool {
	return m.From == "" && m.To == "" && m.Cc == "" && m.Date == "" &&
		m.Subject == "" && m.MessageID == "" &&
		strings.TrimSpace(m.TextBody) == "" &&
		strings.TrimSpace(m.HTMLBody) == "" &&
		len(m.Attachments) == 0 &&
		len(m.Embedded) == 0
}

// Parse decodes raw RFC 5322 / MIME bytes into a Message.
func Parse(b []byte) (*Message, error) {
	if len(strings.TrimSpace(string(b))) == 0 {
		return &Message{}, &Error{Kind: KindEmpty, Msg: "empty email input"}
	}
	parts := 0
	return parseMessage(b, 0, &parts)
}

func parseMessage(b []byte, depth int, partCount *int) (*Message, error) {
	headers, body := splitHeaderBody(b)
	msg := &Message{Headers: headers}
	for _, h := range headers {
		val := decodeRFC2047(h.Value)
		switch strings.ToLower(h.Name) {
		case "from":
			if msg.From == "" {
				msg.From = val
			}
		case "to":
			if msg.To == "" {
				msg.To = val
			} else if val != "" {
				msg.To += ", " + val
			}
		case "cc":
			if msg.Cc == "" {
				msg.Cc = val
			} else if val != "" {
				msg.Cc += ", " + val
			}
		case "date":
			if msg.Date == "" {
				msg.Date = val
			}
		case "subject":
			if msg.Subject == "" {
				msg.Subject = val
			}
		case "message-id":
			if msg.MessageID == "" {
				msg.MessageID = strings.TrimSpace(h.Value)
			}
		}
	}
	walkPart(headers, body, depth, partCount, msg)
	if msg.isEmpty() {
		return msg, &Error{Kind: KindEmpty, Msg: "no headers, body, or attachments found"}
	}
	return msg, nil
}

// OpenFile reads path from disk and parses it as an EML message.
func OpenFile(path string) (*Message, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return &Message{}, &Error{Kind: KindRead, Path: path, Err: err}
	}
	msg, err := Parse(b)
	if err != nil {
		var ee *Error
		if errors.As(err, &ee) && ee.Path == "" {
			ee.Path = path
		}
		return msg, err
	}
	return msg, nil
}

// Decode converts raw EML bytes into the shared docir.Document IR.
func Decode(b []byte) (*docir.Document, error) {
	msg, err := Parse(b)
	if err != nil {
		return &docir.Document{}, err
	}
	return msg.ToDocument()
}

// ToMarkdown parses raw EML bytes and renders them as Markdown along with any
// non-fatal warnings encountered while decoding parts.
func ToMarkdown(b []byte) (string, []string, error) {
	msg, err := Parse(b)
	if err != nil {
		return "", msg.Warnings, err
	}
	return msg.Markdown(), msg.Warnings, nil
}

// ConvertFile reads an EML file at path, writes its Markdown output to outDir
// (or next to path when outDir is empty), and returns non-fatal warnings.
func ConvertFile(path, outDir string) ([]string, error) {
	msg, err := OpenFile(path)
	if err != nil {
		return msg.Warnings, err
	}
	md := msg.Markdown()
	out := docir.MarkdownOutPath(path, outDir)
	if err := os.WriteFile(out, []byte(md), 0o644); err != nil {
		return msg.Warnings, &Error{Kind: KindRead, Path: out, Msg: "write markdown", Err: err}
	}
	return msg.Warnings, nil
}

package eml

import (
	"bytes"
	"strings"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// splitHeaderBody separates RFC 5322 headers from the body at the first blank
// line and unfolds folded continuation lines (CRLF/LF followed by SP/HTAB).
func splitHeaderBody(b []byte) ([]Header, []byte) {
	if bytes.HasPrefix(b, utf8BOM) {
		b = b[len(utf8BOM):]
	}
	headerBytes := b
	var body []byte
	for off := 0; off < len(b); {
		end := bytes.IndexByte(b[off:], '\n')
		var line []byte
		next := len(b)
		if end >= 0 {
			line = b[off : off+end]
			next = off + end + 1
		} else {
			line = b[off:]
		}
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if len(line) == 0 {
			headerBytes = b[:off]
			body = b[next:]
			break
		}
		off = next
	}

	var headers []Header
	for off := 0; off < len(headerBytes); {
		end := bytes.IndexByte(headerBytes[off:], '\n')
		var line []byte
		next := len(headerBytes)
		if end >= 0 {
			line = headerBytes[off : off+end]
			next = off + end + 1
		} else {
			line = headerBytes[off:]
		}
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if len(line) == 0 {
			off = next
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && len(headers) > 0 {
			cont := strings.TrimSpace(string(line))
			if cont != "" {
				headers[len(headers)-1].Value += " " + cont
			}
			off = next
			continue
		}
		colon := bytes.IndexByte(line, ':')
		if colon > 0 {
			name := strings.TrimSpace(string(line[:colon]))
			val := strings.TrimSpace(string(line[colon+1:]))
			headers = append(headers, Header{Name: name, Value: val})
		}
		off = next
	}
	return headers, body
}

func headerValue(headers []Header, name string) string {
	for _, h := range headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// splitMultipart splits a MIME multipart body on --<boundary> delimiter lines,
// ignoring preamble and epilogue. It returns ok=false when no boundary line is
// found.
func splitMultipart(body []byte, boundary string) ([][]byte, bool) {
	if boundary == "" {
		return nil, false
	}
	delim := "--" + boundary
	closing := delim + "--"

	var parts [][]byte
	inPart := false
	partStart := 0
	found := false

	for off := 0; off < len(body); {
		end := bytes.IndexByte(body[off:], '\n')
		var rawLine []byte
		next := len(body)
		if end >= 0 {
			rawLine = body[off : off+end]
			next = off + end + 1
		} else {
			rawLine = body[off:]
		}
		line := strings.TrimRight(string(rawLine), "\r \t")
		if line == delim || line == closing {
			found = true
			if inPart {
				chunk := trimTrailingCRLF(body[partStart:off])
				parts = append(parts, chunk)
			}
			if line == closing {
				return parts, true
			}
			inPart = true
			partStart = next
		}
		off = next
	}
	if inPart && partStart < len(body) {
		chunk := trimTrailingCRLF(body[partStart:])
		if len(chunk) > 0 {
			parts = append(parts, chunk)
		}
	}
	return parts, found
}

func trimTrailingCRLF(b []byte) []byte {
	if bytes.HasSuffix(b, []byte("\r\n")) {
		return b[:len(b)-2]
	}
	if bytes.HasSuffix(b, []byte("\n")) {
		return b[:len(b)-1]
	}
	return b
}

func decodeTransferEncoding(body []byte, encoding string, msg *Message) []byte {
	enc := strings.ToLower(strings.TrimSpace(encoding))
	switch enc {
	case "", "7bit", "8bit", "binary":
		return body
	case "base64":
		decoded, ok := decodeBase64(body)
		if !ok {
			msg.warn("invalid base64 characters ignored")
		}
		return decoded
	case "quoted-printable":
		return decodeQuotedPrintable(body, false)
	default:
		msg.warn("unknown content-transfer-encoding %s", enc)
		return body
	}
}

func walkPart(headers []Header, body []byte, depth int, partCount *int, msg *Message) {
	if depth > maxMIMEDepth {
		msg.warn("max MIME depth exceeded")
		return
	}
	*partCount++
	if *partCount > maxMIMEParts {
		msg.warn("max MIME part count exceeded")
		return
	}

	ctRaw := headerValue(headers, "Content-Type")
	mediaType, ctParams := parseMediaType(ctRaw)
	if mediaType == "" {
		mediaType = "text/plain"
	}
	charset := ctParams["charset"]

	cdRaw := headerValue(headers, "Content-Disposition")
	dispType, cdParams := parseMediaType(cdRaw)
	filename := cdParams["filename"]
	if filename == "" {
		filename = ctParams["name"]
	}
	contentID := strings.Trim(strings.TrimSpace(headerValue(headers, "Content-ID")), "<>")
	cte := headerValue(headers, "Content-Transfer-Encoding")

	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := ctParams["boundary"]
		parts, ok := splitMultipart(body, boundary)
		if !ok {
			msg.warn("missing or unmatched MIME boundary for %s", mediaType)
			return
		}
		for _, p := range parts {
			ph, pb := splitHeaderBody(p)
			walkPart(ph, pb, depth+1, partCount, msg)
		}
		return
	}

	decoded := decodeTransferEncoding(body, cte, msg)
	if len(decoded) > maxDecodedBytes {
		msg.warn("decoded part truncated at size limit")
		decoded = decoded[:maxDecodedBytes]
	}

	if mediaType == "message/rfc822" {
		embedded, err := parseMessage(decoded, depth+1, partCount)
		if err != nil {
			msg.warn("failed to parse embedded message/rfc822")
			return
		}
		msg.Warnings = append(msg.Warnings, embedded.Warnings...)
		msg.Embedded = append(msg.Embedded, embedded)
		return
	}

	isAttachment := dispType == "attachment" ||
		(filename != "" && !strings.HasPrefix(mediaType, "text/")) ||
		(mediaType != "text/plain" && mediaType != "text/html")

	if isAttachment {
		inline := dispType == "inline" || (dispType == "" && strings.HasPrefix(mediaType, "image/"))
		msg.Attachments = append(msg.Attachments, Attachment{
			Filename:    filename,
			ContentType: mediaType,
			ContentID:   contentID,
			Inline:      inline,
			Size:        len(decoded),
			Data:        decoded,
		})
		return
	}

	text := decodeCharset(decoded, charset)
	if mediaType == "text/html" {
		if msg.HTMLBody == "" {
			msg.HTMLBody = text
		} else {
			msg.HTMLBody += "\n" + text
		}
		return
	}
	if msg.TextBody == "" {
		msg.TextBody = text
	} else {
		msg.TextBody += "\n" + text
	}
}

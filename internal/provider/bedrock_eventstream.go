// Package provider - AWS Event Stream decoding and the SigV4 digest primitives.
//
// ConverseStream does not use SSE but the binary frame format of AWS Event Stream:
//
//	total length (4) | headers length (4) | prelude CRC32 (4) | headers | payload | message CRC32 (4)
//
// All integers are big-endian. The headers are a series of "name length (1) | name | value type (1) | value",
// and the event type is in the ":event-type" string header (e.g. contentBlockDelta).
// This file implements only the minimum needed for reading: fixed-size types such as boolean and integer are skipped safely.
package provider

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// sha256Hex returns the lowercase hex SHA-256 digest of the data (the SigV4 payload hash).
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// hmacSHA256 returns the HMAC-SHA256 of data under key (SigV4 signing key derivation).
func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

const (
	// eventStreamMaxFrame caps the length of one frame, so a corrupt length field cannot cause a huge allocation.
	eventStreamMaxFrame = 16 << 20
	// eventStreamPreludeLen is the size of the prelude (total length + headers length + prelude CRC) in bytes.
	eventStreamPreludeLen = 12
	// eventStreamCRCLen is the size of the trailing message CRC in bytes.
	eventStreamCRCLen = 4
)

// readEventStream decodes AWS Event Stream frame by frame and calls handle(eventType, payload) for each event frame.
//
// Frames of type message (including ones without a payload, such as messageStop) go to handle; exception and error
// frames are turned into an error carrying ":exception-type" (or ":error-code") and ":error-message".
func readEventStream(r io.Reader, handle func(eventType string, payload []byte) error) error {
	prelude := make([]byte, eventStreamPreludeLen)
	for {
		if _, err := io.ReadFull(r, prelude); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("读取事件帧头失败：%w", err)
		}
		totalLen := int(binary.BigEndian.Uint32(prelude[0:4]))
		headersLen := int(binary.BigEndian.Uint32(prelude[4:8]))
		if totalLen < eventStreamPreludeLen+eventStreamCRCLen || totalLen > eventStreamMaxFrame ||
			headersLen < 0 || headersLen > totalLen-eventStreamPreludeLen-eventStreamCRCLen {
			return fmt.Errorf("事件帧长度非法：total=%d headers=%d", totalLen, headersLen)
		}

		rest := make([]byte, totalLen-eventStreamPreludeLen)
		if _, err := io.ReadFull(r, rest); err != nil {
			return fmt.Errorf("读取事件帧内容失败：%w", err)
		}
		headers := rest[:headersLen]
		payload := rest[headersLen : len(rest)-eventStreamCRCLen]

		messageType, eventType, errorCode, errorMessage, err := parseEventStreamHeaders(headers)
		if err != nil {
			return err
		}
		switch messageType {
		case "exception", "error":
			code := firstNonEmpty(errorCode, eventType)
			if errorMessage == "" {
				errorMessage = "no error message"
			}
			return fmt.Errorf("%s: %s", code, errorMessage)
		default:
			if eventType == "" {
				continue
			}
			if err := handle(eventType, payload); err != nil {
				return err
			}
		}
	}
}

// parseEventStreamHeaders parses the headers and returns the message type, event type and error information.
// Only the string headers that are needed are kept; other types are skipped by their length.
func parseEventStreamHeaders(headers []byte) (messageType, eventType, errorCode, errorMessage string, err error) {
	for len(headers) > 0 {
		nameLen := int(headers[0])
		if 1+nameLen+1 > len(headers) {
			return "", "", "", "", errors.New("事件帧头部被截断")
		}
		name := string(headers[1 : 1+nameLen])
		headers = headers[1+nameLen:]

		valueType := headers[0]
		headers = headers[1:]
		var value string
		switch valueType {
		case 0, 1: // true / false have no value bytes
		case 2: // byte
			if len(headers) < 1 {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			headers = headers[1:]
		case 3: // short
			if len(headers) < 2 {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			headers = headers[2:]
		case 4: // integer
			if len(headers) < 4 {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			headers = headers[4:]
		case 5, 8: // long / timestamp
			if len(headers) < 8 {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			headers = headers[8:]
		case 9: // uuid
			if len(headers) < 16 {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			headers = headers[16:]
		case 6, 7: // byte array / string: read the 2-byte length first
			if len(headers) < 2 {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			valueLen := int(binary.BigEndian.Uint16(headers[:2]))
			if len(headers) < 2+valueLen {
				return "", "", "", "", errors.New("事件帧头部值被截断")
			}
			if valueType == 7 {
				value = string(headers[2 : 2+valueLen])
			}
			headers = headers[2+valueLen:]
		default:
			return "", "", "", "", fmt.Errorf("未知的事件帧头部类型 %d", valueType)
		}

		switch name {
		case ":message-type":
			messageType = value
		case ":event-type":
			eventType = value
		case ":exception-type":
			eventType = value
		case ":error-code":
			errorCode = value
		case ":error-message":
			errorMessage = value
		}
	}
	return messageType, eventType, errorCode, errorMessage, nil
}

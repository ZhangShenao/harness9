// Package provider - AWS Event Stream 解码与 SigV4 摘要原语。
//
// ConverseStream 不使用 SSE，而是 AWS Event Stream 二进制帧格式：
//
//	总长度 (4) | 头部长度 (4) | prelude CRC32 (4) | 头部帧 | 负载 | 消息 CRC32 (4)
//
// 所有整数为大端序。头部帧由若干 "名称长度 (1) | 名称 | 值类型 (1) | 值" 组成，
// 事件类型放在 ":event-type" 字符串头里（如 contentBlockDelta）。
// 本文件只实现读取所需的最小集合：字符串 / 布尔 / 整数等定长类型可安全跳过。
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

// sha256Hex 返回数据的 SHA-256 小写十六进制摘要（SigV4 的 payload hash）。
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// hmacSHA256 返回 key 对 data 的 HMAC-SHA256（SigV4 的签名密钥派生）。
func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

const (
	// eventStreamMaxFrame 是单帧长度上限，防止损坏的长度字段导致超大分配。
	eventStreamMaxFrame = 16 << 20
	// eventStreamPreludeLen 是 prelude（总长度 + 头部长度 + prelude CRC）的字节数。
	eventStreamPreludeLen = 12
	// eventStreamCRCLen 是尾部消息 CRC 的字节数。
	eventStreamCRCLen = 4
)

// readEventStream 逐帧解码 AWS Event Stream，对每个事件帧调用 handle(eventType, payload)。
//
// message 类型的帧（messageStop 等无负载帧）交给 handle 处理；exception / error 类型的帧
// 转换为 error 返回，携带 ":exception-type"（或 ":error-code"）与 ":error-message"。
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

// parseEventStreamHeaders 解析头部帧，返回消息类型、事件类型与错误信息。
// 只保留需要的字符串头，其余类型按长度跳过。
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
		case 0, 1: // true / false 无值字节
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
		case 6, 7: // byte array / string：先读 2 字节长度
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

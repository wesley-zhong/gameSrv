package tcp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"gameSrv/pkg/log"
	"io"

	"github.com/panjf2000/gnet/v2"
	"google.golang.org/protobuf/proto"
)

const (
	MaxPackageLen = 16 * 1024
)

type ICodec interface {
	Decode(conn gnet.Conn) ([]byte, error)
	InnerEncode(packet *MsgPacket) ([]byte, error)
	Encode(packet *MsgPacket) ([]byte, error)
}

// DefaultCodec 默认编解码器
type DefaultCodec struct{}

// MsgPacket 消息包
type MsgPacket struct {
	MsgId  int16
	Header proto.Message
	Body   proto.Message
}

var ErrIncompletePacket = errors.New("incomplete packet")

// ErrPacketTooLarge 包长超过MaxPackageLen
var ErrPacketTooLarge = errors.New("packet too large")

// ErrPacketTooShort 包长度不足以包含 msgId/headerLen 字段
var ErrPacketTooShort = errors.New("packet too short")

// ErrInvalidHeaderLen headerLen 超出包范围
var ErrInvalidHeaderLen = errors.New("invalid header length")

// ErrInvalidPacketLen 声明的包长与实际包长不符
var ErrInvalidPacketLen = errors.New("invalid packet length")

// ParsedPacket 解析后的包结构: 各字段均为packet切片的别名(零拷贝),
// 引用底层gnet ring buffer,不得跨React生命周期使用
type ParsedPacket struct {
	MsgId      int16
	HeaderLen  int16
	Header     []byte // InnerHead序列化字节
	Payload    []byte // header之后的负载
	TotalLen   uint32 // 包头声明的长度(含msgId+headerLen+header+payload)
}

func (codec *DefaultCodec) Decode(c gnet.Conn) ([]byte, error) {
	const headerSize = 4

	buf, err := c.Peek(headerSize)
	if err != nil {
		// 区分错误: 缓冲不足(数据未到齐)是正常的拆包等待;
		// 其他错误(连接异常等)需如实上报,让OnTraffic关闭连接而不是永远等数据
		if errors.Is(err, io.ErrShortBuffer) {
			return nil, ErrIncompletePacket
		}
		return nil, err
	}

	msgLen := binary.BigEndian.Uint32(buf[:headerSize])
	if msgLen > MaxPackageLen {
		return nil, ErrPacketTooLarge
	}

	totalPacketSize := headerSize + int(msgLen)
	if c.InboundBuffered() < totalPacketSize {
		return nil, ErrIncompletePacket
	}

	buf, _ = c.Peek(totalPacketSize)
	_, _ = c.Discard(totalPacketSize)
	return buf, nil
}

func (codec *DefaultCodec) InnerEncode(packet *MsgPacket) ([]byte, error) {
	var header []byte
	var headerLen int
	if packet.Header != nil {
		var err error
		header, err = proto.Marshal(packet.Header)
		if err != nil {
			log.Error(err)
			return nil, err
		}
		headerLen = len(header)
	}

	var body []byte
	var bodyLen int
	if packet.Body != nil {
		var err error
		body, err = proto.Marshal(packet.Body)
		if err != nil {
			log.Error(err)
			return nil, err
		}
		bodyLen = len(body)
	}

	msgLen := 2 + 2 + headerLen + bodyLen

	if msgLen > MaxPackageLen {
		err := fmt.Errorf("InnerEncode: packet too large, msgId=%d msgLen=%d max=%d", packet.MsgId, msgLen, MaxPackageLen)
		log.Error(err)
		return nil, err
	}

	result := make([]byte, 0, 4+msgLen)
	result = append(result,
		byte(msgLen>>24), byte(msgLen>>16), byte(msgLen>>8), byte(msgLen),
		byte(packet.MsgId>>8), byte(packet.MsgId),
		byte(headerLen>>8), byte(headerLen),
	)
	if headerLen > 0 {
		result = append(result, header...)
	}
	if bodyLen > 0 {
		result = append(result, body...)
	}
	return result, nil
}

func (codec *DefaultCodec) Encode(packet *MsgPacket) ([]byte, error) {
	if packet.Header != nil {
		err := errors.New("Encode: Header should be nil for client messages")
		log.Error(err)
		return nil, err
	}

	var body []byte
	var bodyLen int
	if packet.Body != nil {
		var err error
		body, err = proto.Marshal(packet.Body)
		if err != nil {
			log.Error(err)
			return nil, err
		}
		bodyLen = len(body)
	}

	msgLen := 2 + bodyLen

	if msgLen > MaxPackageLen {
		err := fmt.Errorf("Encode: packet too large, msgId=%d msgLen=%d max=%d", packet.MsgId, msgLen, MaxPackageLen)
		log.Error(err)
		return nil, err
	}

	result := make([]byte, 0, 4+msgLen)
	result = append(result,
		byte(msgLen>>24), byte(msgLen>>16), byte(msgLen>>8), byte(msgLen),
		byte(packet.MsgId>>8), byte(packet.MsgId),
	)
	if bodyLen > 0 {
		result = append(result, body...)
	}
	return result, nil
}

// 包格式: [4B len] [2B msgId] [2B headerLen] [header] [payload]
// 其中 len 含 msgId+headerLen+header+payload,不含自身4字节
const (
	packetLenHeaderSize = 4
	msgIdOffset         = packetLenHeaderSize
	headerLenOffset     = msgIdOffset + 2
	headerOffset        = headerLenOffset + 2
)

// ParsePacket 解析内部协议包(各服务React复用,替代手写偏移解析):
// 返回的切片均为packet的别名,生命周期同packet(不可跨goroutine/不可持有)
func ParsePacket(packet []byte) (*ParsedPacket, error) {
	if len(packet) < headerOffset {
		return nil, ErrPacketTooShort
	}

	totalLen := binary.BigEndian.Uint32(packet[:packetLenHeaderSize])
	// 声明长度不含自身4字节头
	if int(totalLen)+packetLenHeaderSize > len(packet) {
		return nil, ErrInvalidPacketLen
	}

	msgId := int16(binary.BigEndian.Uint16(packet[msgIdOffset:headerLenOffset]))
	headerLen := int16(binary.BigEndian.Uint16(packet[headerLenOffset:headerOffset]))

	headerEnd := headerOffset + int(headerLen)
	if headerEnd > len(packet) {
		return nil, ErrInvalidHeaderLen
	}

	return &ParsedPacket{
		MsgId:     msgId,
		HeaderLen: headerLen,
		Header:    packet[headerOffset:headerEnd],
		Payload:   packet[headerEnd:],
		TotalLen:  totalLen,
	}, nil
}

package utils

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	WireTypeVarint          = 0
	WireTypeLengthDelimited = 2
)

const (
	FieldVersion        = 1
	FieldValidUntil     = 2
	FieldPageInstanceID = 3
	FieldUnknown8       = 8
)

func encodeVarint(value uint64) []byte {
	buf := make([]byte, binary.MaxVarintLen64)
	n := binary.PutUvarint(buf, value)
	return buf[:n]
}

func decodeVarint(data []byte, offset int) (uint64, int, error) {
	val, n := binary.Uvarint(data[offset:])
	if n <= 0 {
		return 0, offset, errors.New("failed to decode varint")
	}
	return val, offset + n, nil
}

func encodeField(fieldNumber int, wireType int) []byte {
	return encodeVarint(uint64((fieldNumber << 3) | wireType))
}

func decodeField(data []byte, offset int) (int, int, int, error) {
	key, newOffset, err := decodeVarint(data, offset)
	if err != nil {
		return 0, 0, offset, err
	}
	fieldNumber := int(key >> 3)
	wireType := int(key & 0x07)
	return fieldNumber, wireType, newOffset, nil
}

type PageToken struct {
	Version        int
	ValidUntil     int
	PageInstanceID string
	Field8         int
}

func (p *PageToken) Encode() []byte {
	var result []byte

	result = append(result, encodeField(FieldVersion, WireTypeVarint)...)
	result = append(result, encodeVarint(0)...)

	result = append(result, encodeField(FieldValidUntil, WireTypeVarint)...)
	result = append(result, encodeVarint(uint64(p.ValidUntil))...)

	encoded := []byte(p.PageInstanceID)
	result = append(result, encodeField(FieldPageInstanceID, WireTypeLengthDelimited)...)
	result = append(result, encodeVarint(uint64(len(encoded)))...)
	result = append(result, encoded...)

	result = append(result, encodeField(FieldUnknown8, WireTypeVarint)...)
	result = append(result, encodeVarint(0)...)

	return result
}

func (p *PageToken) ToBase64() string {
	return base64.StdEncoding.EncodeToString(p.Encode())
}

func PageTokenFromBase64(value string) (*PageToken, error) {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("base64 decode error: %w", err)
	}

	var (
		version        *int
		validUntil     *int
		pageInstanceID *string
		offset         = 0
	)

	for offset < len(data) {
		fieldNumber, wireType, newOffset, err := decodeField(data, offset)
		if err != nil {
			return nil, fmt.Errorf("decode field error: %w", err)
		}
		offset = newOffset

		switch wireType {
		case WireTypeVarint:
			parsed, newOffset, err := decodeVarint(data, offset)
			if err != nil {
				return nil, fmt.Errorf("decode varint error: %w", err)
			}
			offset = newOffset

			switch fieldNumber {
			case FieldVersion:
				v := int(parsed)
				version = &v
			case FieldValidUntil:
				v := int(parsed)
				validUntil = &v
			}

		case WireTypeLengthDelimited:
			length, newOffset, err := decodeVarint(data, offset)
			if err != nil {
				return nil, fmt.Errorf("decode length error: %w", err)
			}
			offset = newOffset

			raw := data[offset : offset+int(length)]
			offset += int(length)

			if fieldNumber == FieldPageInstanceID {
				s := string(raw)
				pageInstanceID = &s
			}

		default:
			return nil, fmt.Errorf("unsupported wire type: %d", wireType)
		}
	}

	return &PageToken{
		Version:        *version,
		ValidUntil:     *validUntil,
		PageInstanceID: *pageInstanceID,
	}, nil
}

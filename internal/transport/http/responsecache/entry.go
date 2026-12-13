package responsecache

import (
	"encoding/binary"
	"errors"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
)

// entry is a cached response.
type entry struct {
	status      int
	contentType string
	body        []byte
	// validUntil is the moment the handler reported through cachehint, or
	// zero. A hit reports it again, because the handler does not run.
	validUntil time.Time
}

// Encoded layout: version byte, flags byte (bit 0: zstd body), status as
// uint16, validUntil as int64 Unix milliseconds (0 when none was reported),
// content type as a uint16 length and bytes, then the body. Version 1 entries
// had no validUntil; they decode as malformed, so they are misses.
const (
	entryVersion     byte = 2
	entryHeaderSize       = 14
	entryFlagZstd    byte = 1
	compressMinBytes      = 1 << 10
	maxEntryBodySize      = 64 << 20
)

var errBadEntry = errors.New("malformed response cache entry")

var zstdEncoders = sync.Pool{New: func() any {
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		panic(err)
	}
	return encoder
}}

var zstdDecoder = func() *zstd.Decoder {
	decoder, err := zstd.NewReader(nil, zstd.WithDecoderMaxMemory(maxEntryBodySize))
	if err != nil {
		panic(err)
	}
	return decoder
}()

func encodeEntry(value entry) []byte {
	flags := byte(0)
	body := value.body
	if len(body) >= compressMinBytes {
		encoder := zstdEncoders.Get().(*zstd.Encoder)
		body = encoder.EncodeAll(body, nil)
		zstdEncoders.Put(encoder)
		flags |= entryFlagZstd
	}
	contentType := value.contentType
	if len(contentType) > 0xffff {
		contentType = contentType[:0xffff]
	}
	validUntil := int64(0)
	if !value.validUntil.IsZero() {
		validUntil = value.validUntil.UnixMilli()
	}
	out := make([]byte, 0, entryHeaderSize+len(contentType)+len(body))
	out = append(out, entryVersion, flags)
	out = binary.BigEndian.AppendUint16(out, uint16(value.status))
	out = binary.BigEndian.AppendUint64(out, uint64(validUntil))
	out = binary.BigEndian.AppendUint16(out, uint16(len(contentType)))
	out = append(out, contentType...)
	return append(out, body...)
}

func decodeEntry(raw []byte) (entry, error) {
	if len(raw) < entryHeaderSize || raw[0] != entryVersion {
		return entry{}, errBadEntry
	}
	flags := raw[1]
	status := int(binary.BigEndian.Uint16(raw[2:4]))
	validUntil := int64(binary.BigEndian.Uint64(raw[4:12]))
	typeLength := int(binary.BigEndian.Uint16(raw[12:14]))
	if len(raw) < entryHeaderSize+typeLength {
		return entry{}, errBadEntry
	}
	value := entry{status: status, contentType: string(raw[entryHeaderSize : entryHeaderSize+typeLength])}
	if validUntil != 0 {
		value.validUntil = time.UnixMilli(validUntil)
	}
	body := raw[entryHeaderSize+typeLength:]
	if flags&entryFlagZstd != 0 {
		decoded, err := zstdDecoder.DecodeAll(body, nil)
		if err != nil {
			return entry{}, errBadEntry
		}
		body = decoded
	}
	value.body = body
	return value, nil
}

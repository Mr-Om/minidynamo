package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"testing"
)

func TestReadRecordLength(t *testing.T) {
	tests := []struct {
		name    string
		input   []byte
		wantLen uint32
		wantErr error
	}{
		{
			name:    "normal length",
			input:   []byte{0x00, 0x00, 0x00, 0x17},
			wantLen: 23,
			wantErr: nil,
		},
		{
			name:    "larger length",
			input:   []byte{0x00, 0x00, 0x01, 0x00},
			wantLen: 256,
			wantErr: nil,
		},
		{
			name:    "zero length",
			input:   []byte{0x00, 0x00, 0x00, 0x00},
			wantLen: 0,
			wantErr: nil,
		},
		{
			name:    "empty input",
			input:   []byte{},
			wantLen: 0,
			wantErr: io.EOF,
		},
		{
			name:    "incomplete prefix",
			input:   []byte{0x00, 0x00},
			wantLen: 0,
			wantErr: io.ErrUnexpectedEOF,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := bytes.NewReader(tc.input)
			got, err := readRecordLength(r)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("readRecordLength() error = %v, want %v", err, tc.wantErr)
			}
			if got != tc.wantLen {
				t.Fatalf("readRecordLength() = %d, want %d", got, tc.wantLen)
			}
		})
	}
}

func TestValidateRecordLength(t *testing.T) {
	tests := []struct {
		name    string
		length  uint32
		wantErr error
	}{
		{
			name:    "zero length",
			length:  0,
			wantErr: ErrInvalidRecordLength,
		},
		{
			name:    "minimum valid length",
			length:  1,
			wantErr: nil,
		},
		{
			name:    "normal length",
			length:  23,
			wantErr: nil,
		},
		{
			name:    "maximum valid length",
			length:  maxRecordBodySize,
			wantErr: nil,
		},
		{
			name:    "above maximum",
			length:  maxRecordBodySize + 1,
			wantErr: ErrRecordTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRecordLength(tc.length)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("validateRecordLength(%d) error = %v, want %v", tc.length, err, tc.wantErr)
			}
		})
	}
}

func TestDecodeRecordFraming(t *testing.T) {
	prefix := []byte{0x00, 0x00, 0x00, 0x17} // length = 23

	completeRecord, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte("user:101"),
		Value: []byte("Om"),
	})
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	tests := []struct {
		name    string
		input   []byte
		wantErr error
	}{
		{
			name:    "empty reader",
			input:   []byte{},
			wantErr: io.EOF,
		},
		{
			name:    "incomplete prefix",
			input:   []byte{0x00, 0x00},
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "complete prefix with empty body",
			input:   prefix,
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "complete prefix with incomplete body",
			input:   append(append([]byte{}, prefix...), make([]byte, 10)...),
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "complete record",
			input:   completeRecord,
			wantErr: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeRecord(bytes.NewReader(tc.input))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("decodeRecord() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestDecodeRecordRoundTrip(t *testing.T) {
	tests := []struct {
		name   string
		record Record
	}{
		{
			name: "normal PUT",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("name"),
				Value: []byte("Om"),
			},
		},
		{
			name: "PUT with empty value",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("name"),
				Value: []byte{},
			},
		},
		{
			name: "DELETE",
			record: Record{
				Type:  RecordDelete,
				Key:   []byte("name"),
				Value: []byte{},
			},
		},
		{
			name: "binary value",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("data"),
				Value: []byte{0x00, 0x01, 0x7f, 0x80, 0xff},
			},
		},
		{
			name: "binary key",
			record: Record{
				Type:  RecordPut,
				Key:   []byte{0x00, 0x41, 0xff},
				Value: []byte("value"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := encodeRecord(tc.record)
			if err != nil {
				t.Fatalf("encodeRecord() unexpected error = %v", err)
			}

			decoded, err := decodeRecord(bytes.NewReader(encoded))
			if err != nil {
				t.Fatalf("decodeRecord() unexpected error = %v", err)
			}

			if decoded.Type != tc.record.Type {
				t.Errorf("Type = %d, want %d", decoded.Type, tc.record.Type)
			}
			if !bytes.Equal(decoded.Key, tc.record.Key) {
				t.Errorf("Key = %x, want %x", decoded.Key, tc.record.Key)
			}
			if !bytes.Equal(decoded.Value, tc.record.Value) {
				t.Errorf("Value = %x, want %x", decoded.Value, tc.record.Value)
			}
		})
	}
}

func TestDecodeRecordCorruptedValue(t *testing.T) {
	record := Record{
		Type:  RecordPut,
		Key:   []byte("user:101"),
		Value: []byte("Om"),
	}

	encoded, err := encodeRecord(record)
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	// Flip bits in the first byte of the value field (after length prefix, 9-byte header, and key).
	valueOffset := recordLengthSize + recordTypeSize + keyLengthSize + valueLengthSize + len(record.Key)
	encoded[valueOffset] ^= 0xff

	_, err = decodeRecord(bytes.NewReader(encoded))
	if !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrInvalidChecksum)
	}
}

func TestDecodeRecordInvalidTypeWithValidChecksum(t *testing.T) {
	encoded, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte("user:101"),
		Value: []byte("Om"),
	})
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	// Mutate the type byte to an unknown operation and recompute CRC32 so the
	// decoder reaches validateRecord() instead of failing checksum verification.
	encoded[recordLengthSize] = 0x03
	checksumOffset := len(encoded) - checksumSize
	checksum := crc32.ChecksumIEEE(encoded[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(encoded[checksumOffset:], checksum)

	_, err = decodeRecord(bytes.NewReader(encoded))
	if !errors.Is(err, ErrInvalidRecordType) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrInvalidRecordType)
	}
}

func TestDecodeRecordEmptyKeyWithValidChecksum(t *testing.T) {
	value := []byte("Om")
	bodyLen := recordTypeSize + keyLengthSize + valueLengthSize + len(value) + checksumSize
	frame := make([]byte, recordLengthSize+bodyLen)

	binary.BigEndian.PutUint32(frame[0:4], uint32(bodyLen))
	frame[4] = byte(RecordPut)
	binary.BigEndian.PutUint32(frame[5:9], 0) // empty key length
	binary.BigEndian.PutUint32(frame[9:13], uint32(len(value)))
	copy(frame[13:], value)

	checksumOffset := len(frame) - checksumSize
	checksum := crc32.ChecksumIEEE(frame[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(frame[checksumOffset:], checksum)

	_, err := decodeRecord(bytes.NewReader(frame))
	if !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrEmptyKey)
	}
}

func TestDecodeRecordDeleteWithValueWithValidChecksum(t *testing.T) {
	encoded, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte("user:101"),
		Value: []byte("Om"),
	})
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	encoded[recordLengthSize] = byte(RecordDelete)
	checksumOffset := len(encoded) - checksumSize
	checksum := crc32.ChecksumIEEE(encoded[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(encoded[checksumOffset:], checksum)

	_, err = decodeRecord(bytes.NewReader(encoded))
	if !errors.Is(err, ErrDeleteWithValue) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrDeleteWithValue)
	}
}

func TestDecodeRecordKeyTooLargeWithValidChecksum(t *testing.T) {
	key := make([]byte, maxKeySize+1)
	bodyLen := recordTypeSize + keyLengthSize + valueLengthSize + len(key) + checksumSize
	frame := make([]byte, recordLengthSize+bodyLen)

	binary.BigEndian.PutUint32(frame[0:4], uint32(bodyLen))
	frame[4] = byte(RecordPut)
	binary.BigEndian.PutUint32(frame[5:9], uint32(len(key)))
	binary.BigEndian.PutUint32(frame[9:13], 0)
	copy(frame[13:], key)

	checksumOffset := len(frame) - checksumSize
	checksum := crc32.ChecksumIEEE(frame[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(frame[checksumOffset:], checksum)

	_, err := decodeRecord(bytes.NewReader(frame))
	if !errors.Is(err, ErrKeyTooLarge) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrKeyTooLarge)
	}
}

func TestDecodeRecordValueTooLargeWithValidChecksum(t *testing.T) {
	key := []byte("k")
	value := make([]byte, maxValueSize+1)
	bodyLen := recordTypeSize + keyLengthSize + valueLengthSize + len(key) + len(value) + checksumSize
	frame := make([]byte, recordLengthSize+bodyLen)

	binary.BigEndian.PutUint32(frame[0:4], uint32(bodyLen))
	frame[4] = byte(RecordPut)
	binary.BigEndian.PutUint32(frame[5:9], uint32(len(key)))
	binary.BigEndian.PutUint32(frame[9:13], uint32(len(value)))
	copy(frame[13:], key)
	copy(frame[13+len(key):], value)

	checksumOffset := len(frame) - checksumSize
	checksum := crc32.ChecksumIEEE(frame[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(frame[checksumOffset:], checksum)

	_, err := decodeRecord(bytes.NewReader(frame))
	if !errors.Is(err, ErrValueTooLarge) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrValueTooLarge)
	}
}

func TestDecodeRecordMismatchedBodyLengthWithValidChecksum(t *testing.T) {
	tests := []struct {
		name   string
		keyLen uint32
	}{
		{
			name:   "declared lengths exceed body size",
			keyLen: 10, // actual key is 8 bytes
		},
		{
			name:   "declared lengths smaller than body size",
			keyLen: 4, // actual key is 8 bytes
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := encodeRecord(Record{
				Type:  RecordPut,
				Key:   []byte("user:101"),
				Value: []byte("Om"),
			})
			if err != nil {
				t.Fatalf("encodeRecord() unexpected error = %v", err)
			}

			binary.BigEndian.PutUint32(encoded[recordLengthSize+recordTypeSize:recordLengthSize+recordTypeSize+keyLengthSize], tc.keyLen)
			checksumOffset := len(encoded) - checksumSize
			checksum := crc32.ChecksumIEEE(encoded[recordLengthSize:checksumOffset])
			binary.BigEndian.PutUint32(encoded[checksumOffset:], checksum)

			_, err = decodeRecord(bytes.NewReader(encoded))
			if !errors.Is(err, ErrInvalidRecordLength) {
				t.Fatalf("decodeRecord() error = %v, want %v", err, ErrInvalidRecordLength)
			}
		})
	}
}

func TestDecodeRecordTrailingBytesWithValidChecksum(t *testing.T) {
	encoded, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte("user:101"),
		Value: []byte("Om"),
	})
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	// Keep declared key/value lengths unchanged, insert extra bytes before the
	// checksum, and update both record-length prefix and CRC32.
	bodyWithoutChecksum := encoded[recordLengthSize : len(encoded)-checksumSize]
	extra := []byte("extra")
	newBody := append(append([]byte{}, bodyWithoutChecksum...), extra...)

	newRecordLen := len(newBody) + checksumSize
	frame := make([]byte, recordLengthSize+newRecordLen)
	binary.BigEndian.PutUint32(frame[0:4], uint32(newRecordLen))
	copy(frame[recordLengthSize:], newBody)

	checksumOffset := len(frame) - checksumSize
	checksum := crc32.ChecksumIEEE(frame[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(frame[checksumOffset:], checksum)

	_, err = decodeRecord(bytes.NewReader(frame))
	if !errors.Is(err, ErrInvalidRecordLength) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrInvalidRecordLength)
	}
}

func TestDecodeRecordBodyTooShort(t *testing.T) {
	const bodyLen = minRecordBodySize - 1 // 12 bytes
	frame := make([]byte, recordLengthSize+bodyLen)
	binary.BigEndian.PutUint32(frame[0:4], bodyLen)

	_, err := decodeRecord(bytes.NewReader(frame))
	if !errors.Is(err, ErrInvalidRecordLength) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrInvalidRecordLength)
	}
}

func TestDecodeRecordCorruptedChecksum(t *testing.T) {
	encoded, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte("user:101"),
		Value: []byte("Om"),
	})
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	// Flip bits in the last byte of the trailing CRC32 checksum.
	encoded[len(encoded)-1] ^= 0xff

	_, err = decodeRecord(bytes.NewReader(encoded))
	if !errors.Is(err, ErrInvalidChecksum) {
		t.Fatalf("decodeRecord() error = %v, want %v", err, ErrInvalidChecksum)
	}
}

func TestDecodeRecordInvalidLengthPrefix(t *testing.T) {
	tests := []struct {
		name    string
		length  uint32
		wantErr error
	}{
		{
			name:    "zero length prefix",
			length:  0,
			wantErr: ErrInvalidRecordLength,
		},
		{
			name:    "above maxRecordBodySize",
			length:  maxRecordBodySize + 1,
			wantErr: ErrRecordTooLarge,
		},
		{
			name:    "max uint32 length prefix",
			length:  0xffffffff,
			wantErr: ErrRecordTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Only the 4-byte prefix is provided; decoder must reject before allocating/reading the body.
			prefix := make([]byte, recordLengthSize)
			binary.BigEndian.PutUint32(prefix, tc.length)

			_, err := decodeRecord(bytes.NewReader(prefix))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("decodeRecord() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestDecodeRecordMultipleSequential(t *testing.T) {
	want := []Record{
		{Type: RecordPut, Key: []byte("user:101"), Value: []byte("Om")},
		{Type: RecordDelete, Key: []byte("user:101"), Value: []byte{}},
		{Type: RecordPut, Key: []byte("user:102"), Value: []byte("Asha")},
	}

	var stream []byte
	for _, rec := range want {
		encoded, err := encodeRecord(rec)
		if err != nil {
			t.Fatalf("encodeRecord() unexpected error = %v", err)
		}
		stream = append(stream, encoded...)
	}

	r := bytes.NewReader(stream)
	for i, w := range want {
		got, err := decodeRecord(r)
		if err != nil {
			t.Fatalf("record %d: decodeRecord() unexpected error = %v", i, err)
		}
		if got.Type != w.Type {
			t.Errorf("record %d: Type = %d, want %d", i, got.Type, w.Type)
		}
		if !bytes.Equal(got.Key, w.Key) {
			t.Errorf("record %d: Key = %q, want %q", i, got.Key, w.Key)
		}
		if !bytes.Equal(got.Value, w.Value) {
			t.Errorf("record %d: Value = %q, want %q", i, got.Value, w.Value)
		}
	}

	if _, err := decodeRecord(r); !errors.Is(err, io.EOF) {
		t.Fatalf("after final record: decodeRecord() error = %v, want %v", err, io.EOF)
	}
}

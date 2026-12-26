package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"
)

func TestEncodeRecord(t *testing.T) {
	tests := []struct {
		name   string
		record Record
	}{
		{
			name: "valid PUT with normal value",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("user:101"),
				Value: []byte("Om"),
			},
		},
		{
			name: "valid PUT with empty value",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("user:101"),
				Value: []byte{},
			},
		},
		{
			name: "valid DELETE",
			record: Record{
				Type:  RecordDelete,
				Key:   []byte("user:101"),
				Value: nil,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			buf, err := encodeRecord(tc.record)
			if err != nil {
				t.Fatalf("encodeRecord() unexpected error = %v", err)
			}

			headerSize := recordLengthSize + recordTypeSize + keyLengthSize + valueLengthSize
			wantTotalSize := headerSize + len(tc.record.Key) + len(tc.record.Value) + checksumSize
			if len(buf) != wantTotalSize {
				t.Fatalf("len(buf) = %d, want %d", len(buf), wantTotalSize)
			}

			wantRecordLength := uint32(wantTotalSize - recordLengthSize)
			if got := binary.BigEndian.Uint32(buf[0:4]); got != wantRecordLength {
				t.Errorf("record length = %d, want %d", got, wantRecordLength)
			}

			if got := RecordType(buf[4]); got != tc.record.Type {
				t.Errorf("record type = %d, want %d", got, tc.record.Type)
			}

			if got := binary.BigEndian.Uint32(buf[5:9]); got != uint32(len(tc.record.Key)) {
				t.Errorf("key length = %d, want %d", got, len(tc.record.Key))
			}

			if got := binary.BigEndian.Uint32(buf[9:13]); got != uint32(len(tc.record.Value)) {
				t.Errorf("value length = %d, want %d", got, len(tc.record.Value))
			}

			keyOffset := headerSize
			valueOffset := keyOffset + len(tc.record.Key)
			checksumOffset := valueOffset + len(tc.record.Value)

			if got := buf[keyOffset:valueOffset]; !bytes.Equal(got, tc.record.Key) {
				t.Errorf("key = %q, want %q", got, tc.record.Key)
			}

			if got := buf[valueOffset:checksumOffset]; !bytes.Equal(got, tc.record.Value) {
				t.Errorf("value = %q, want %q", got, tc.record.Value)
			}

			wantChecksum := crc32.ChecksumIEEE(buf[recordLengthSize:checksumOffset])
			if got := binary.BigEndian.Uint32(buf[checksumOffset:]); got != wantChecksum {
				t.Errorf("checksum = %#x, want %#x", got, wantChecksum)
			}
		})
	}
}

// TestEncodeRecordExactBytes verifies the full wire format against a hardcoded
// golden byte sequence whose CRC32 was computed independently (Python zlib.crc32),
// avoiding circular validation with the encoder's own offset/checksum logic.
func TestEncodeRecordExactBytes(t *testing.T) {
	got, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte("A"),
		Value: []byte("B"),
	})
	if err != nil {
		t.Fatalf("encodeRecord() unexpected error = %v", err)
	}

	want := []byte{
		0x00, 0x00, 0x00, 0x0f, // Record length: 15 bytes
		0x01,                   // Operation type: RecordPut
		0x00, 0x00, 0x00, 0x01, // Key length: 1
		0x00, 0x00, 0x00, 0x01, // Value length: 1
		'A',                    // Key
		'B',                    // Value
		0x7c, 0x0c, 0x51, 0x57, // CRC32 (IEEE) of bytes 4..14
	}

	if !bytes.Equal(got, want) {
		t.Fatalf("encodeRecord() = %x, want %x", got, want)
	}
}

func TestEncodeRecordInvalid(t *testing.T) {
	buf, err := encodeRecord(Record{
		Type:  RecordPut,
		Key:   []byte{},
		Value: []byte("Om"),
	})
	if !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("encodeRecord() error = %v, want %v", err, ErrEmptyKey)
	}
	if buf != nil {
		t.Fatalf("encodeRecord() buf = %v, want nil", buf)
	}
}

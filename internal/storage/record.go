package storage

import (
	"errors"
	"fmt"
)

const (
	// maxKeySize limits keys to 1 KiB.
	maxKeySize = 1 << 10
	// maxValueSize limits values to 16 MiB.
	maxValueSize = 16 << 20

	// Shared binary record format field sizes (in bytes).
	recordTypeSize   = 1
	keyLengthSize    = 4
	valueLengthSize  = 4
	checksumSize     = 4
	recordLengthSize = 4

	// minRecordBodySize is the smallest structurally complete body
	// ([Type][KeyLength][ValueLength][CRC32], excluding Key/Value).
	minRecordBodySize = recordTypeSize +
		keyLengthSize +
		valueLengthSize +
		checksumSize

	// maxRecordBodySize bounds the length prefix (excludes recordLengthSize itself)
	// so corrupted WAL entries cannot trigger huge memory allocations.
	maxRecordBodySize = recordTypeSize +
		keyLengthSize +
		valueLengthSize +
		maxKeySize +
		maxValueSize +
		checksumSize
)

var (
	ErrInvalidRecordType   = errors.New("invalid record type")
	ErrEmptyKey            = errors.New("key must not be empty")
	ErrKeyTooLarge         = errors.New("key exceeds maximum size")
	ErrValueTooLarge       = errors.New("value exceeds maximum size")
	ErrDeleteWithValue     = errors.New("delete record must not have a value")
	ErrInvalidRecordLength = errors.New("invalid record length")
	ErrRecordTooLarge      = errors.New("record exceeds maximum size")
	ErrInvalidChecksum     = errors.New("invalid record checksum")
)

// RecordType identifies the WAL operation. Using a named byte type provides
// compile-time type safety over raw bytes with zero runtime overhead.
type RecordType byte

const (
	RecordPut    RecordType = 1
	RecordDelete RecordType = 2
)

// Record represents a single WAL mutation. Keys and values use []byte to
// support arbitrary binary payloads.
type Record struct {
	Type  RecordType
	Key   []byte
	Value []byte
}

// validateRecord enforces record invariants before encoding or persistence.
// Empty values are allowed on PUT so an existing key with an empty value
// remains distinct from a missing key; DELETE forbids values because a
// tombstone carries no payload.
func validateRecord(record Record) error {
	// Runtime check is required because Go allows explicit casts like RecordType(99).
	if record.Type != RecordPut && record.Type != RecordDelete {
		return fmt.Errorf("%w: %d", ErrInvalidRecordType, record.Type)
	}
	if len(record.Key) == 0 {
		return ErrEmptyKey
	}
	if len(record.Key) > maxKeySize {
		return fmt.Errorf("%w: got %d bytes, max %d", ErrKeyTooLarge, len(record.Key), maxKeySize)
	}
	if record.Type == RecordDelete && len(record.Value) > 0 {
		return fmt.Errorf("%w: got %d bytes", ErrDeleteWithValue, len(record.Value))
	}
	if len(record.Value) > maxValueSize {
		return fmt.Errorf("%w: got %d bytes, max %d", ErrValueTooLarge, len(record.Value), maxValueSize)
	}
	return nil
}

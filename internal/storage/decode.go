package storage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

// readRecordLength reads the 4-byte big-endian record length prefix.
// Errors are returned unwrapped so callers can distinguish a clean io.EOF
// (no more records) from io.ErrUnexpectedEOF (truncated length prefix).
func readRecordLength(r io.Reader) (uint32, error) {
	buf := make([]byte, recordLengthSize)
	if _, err := io.ReadFull(r, buf); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(buf), nil
}

// validateRecordLength rejects zero-length and oversized record bodies before
// the decoder allocates memory for the frame.
func validateRecordLength(length uint32) error {
	if length == 0 {
		return fmt.Errorf("%w: got %d", ErrInvalidRecordLength, length)
	}
	if length > maxRecordBodySize {
		return fmt.Errorf("%w: got %d bytes, max %d", ErrRecordTooLarge, length, maxRecordBodySize)
	}
	return nil
}

// decodeRecord reads and frames a single WAL record from r.
// A clean io.EOF while reading the length prefix means no more records remain.
// Once a length prefix has been read, any EOF before the full body arrives
// indicates a truncated record and is reported as io.ErrUnexpectedEOF.
func decodeRecord(r io.Reader) (Record, error) {
	length, err := readRecordLength(r)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return Record{}, io.EOF
		}
		return Record{}, err
	}

	if err := validateRecordLength(length); err != nil {
		return Record{}, err
	}

	body := make([]byte, int(length))
	if _, err := io.ReadFull(r, body); err != nil {
		if errors.Is(err, io.EOF) {
			return Record{}, io.ErrUnexpectedEOF
		}
		return Record{}, err
	}

	if len(body) < minRecordBodySize {
		return Record{}, fmt.Errorf("%w: got %d bytes, min %d", ErrInvalidRecordLength, len(body), minRecordBodySize)
	}

	recordType := RecordType(body[0])
	keyLen := binary.BigEndian.Uint32(body[1:5])
	valueLen := binary.BigEndian.Uint32(body[5:9])

	if keyLen > maxKeySize {
		return Record{}, fmt.Errorf("%w: got %d bytes, max %d", ErrKeyTooLarge, keyLen, maxKeySize)
	}
	if valueLen > maxValueSize {
		return Record{}, fmt.Errorf("%w: got %d bytes, max %d", ErrValueTooLarge, valueLen, maxValueSize)
	}

	// Ensure declared key/value lengths match the actual frame body size exactly,
	// catching both truncated fields and unexpected trailing bytes.
	expectedBodySize := minRecordBodySize + int(keyLen) + int(valueLen)
	if len(body) != expectedBodySize {
		return Record{}, fmt.Errorf("%w: body length %d does not match expected %d", ErrInvalidRecordLength, len(body), expectedBodySize)
	}

	headerSize := recordTypeSize + keyLengthSize + valueLengthSize
	checksumOffset := headerSize + int(keyLen) + int(valueLen)
	storedChecksum := binary.BigEndian.Uint32(body[checksumOffset:])
	actualChecksum := crc32.ChecksumIEEE(body[:checksumOffset])
	if actualChecksum != storedChecksum {
		return Record{}, fmt.Errorf("%w: stored %#x, calculated %#x", ErrInvalidChecksum, storedChecksum, actualChecksum)
	}

	keyOffset := headerSize
	valueOffset := keyOffset + int(keyLen)

	// Full slice expressions cap Key/Value capacity to their lengths so an
	// append by a caller cannot overwrite adjacent bytes in body.
	record := Record{
		Type:  recordType,
		Key:   body[keyOffset:valueOffset:valueOffset],
		Value: body[valueOffset:checksumOffset:checksumOffset],
	}

	if err := validateRecord(record); err != nil {
		return Record{}, err
	}

	return record, nil
}

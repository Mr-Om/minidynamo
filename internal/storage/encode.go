package storage

import (
	"encoding/binary"
	"hash/crc32"
)

// encodeRecord serializes a validated Record into the binary WAL frame format:
//
//	[RecordLength:4][Type:1][KeyLength:4][ValueLength:4][Key:var][Value:var][CRC32:4]
//
// All multi-byte integers are big-endian. RecordLength excludes the 4-byte
// length prefix itself. On failure, it returns (nil, err) so callers never
// receive a partially populated buffer.
func encodeRecord(record Record) ([]byte, error) {
	if err := validateRecord(record); err != nil {
		return nil, err
	}

	// uint32 conversions below are safe because validateRecord bounds key size
	// to maxKeySize (1 KiB) and value size to maxValueSize (16 MiB).
	totalSize := recordLengthSize +
		recordTypeSize +
		keyLengthSize +
		valueLengthSize +
		len(record.Key) +
		len(record.Value) +
		checksumSize

	buf := make([]byte, totalSize)

	binary.BigEndian.PutUint32(buf[0:4], uint32(totalSize-recordLengthSize))
	buf[4] = byte(record.Type)
	binary.BigEndian.PutUint32(buf[5:9], uint32(len(record.Key)))
	binary.BigEndian.PutUint32(buf[9:13], uint32(len(record.Value)))

	keyOffset := recordLengthSize + recordTypeSize + keyLengthSize + valueLengthSize
	copy(buf[keyOffset:], record.Key)

	valueOffset := keyOffset + len(record.Key)
	copy(buf[valueOffset:], record.Value)

	// CRC32 (IEEE) covers [Type][KeyLength][ValueLength][Key][Value]; it
	// excludes the leading RecordLength prefix and the trailing checksum.
	checksumOffset := valueOffset + len(record.Value)
	checksum := crc32.ChecksumIEEE(buf[recordLengthSize:checksumOffset])
	binary.BigEndian.PutUint32(buf[checksumOffset:], checksum)

	return buf, nil
}

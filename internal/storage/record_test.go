package storage

import (
	"errors"
	"testing"
)

func TestValidateRecord(t *testing.T) {
	tests := []struct {
		name    string
		record  Record
		wantErr error
	}{
		{
			name: "valid PUT with normal value",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("user:101"),
				Value: []byte("Om"),
			},
			wantErr: nil,
		},
		{
			name: "valid PUT with empty value",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("user:101"),
				Value: []byte{},
			},
			wantErr: nil,
		},
		{
			name: "valid DELETE with nil value",
			record: Record{
				Type:  RecordDelete,
				Key:   []byte("user:101"),
				Value: nil,
			},
			wantErr: nil,
		},
		{
			name: "valid DELETE with empty slice",
			record: Record{
				Type:  RecordDelete,
				Key:   []byte("user:101"),
				Value: []byte{},
			},
			wantErr: nil,
		},
		{
			name: "invalid record type",
			record: Record{
				Type:  RecordType(99),
				Key:   []byte("user:101"),
				Value: []byte("Om"),
			},
			wantErr: ErrInvalidRecordType,
		},
		{
			name: "empty key",
			record: Record{
				Type:  RecordPut,
				Key:   []byte{},
				Value: []byte("Om"),
			},
			wantErr: ErrEmptyKey,
		},
		{
			name: "key exactly 1 KiB",
			record: Record{
				Type:  RecordPut,
				Key:   make([]byte, maxKeySize),
				Value: []byte("Om"),
			},
			wantErr: nil,
		},
		{
			name: "key larger than 1 KiB",
			record: Record{
				Type:  RecordPut,
				Key:   make([]byte, maxKeySize+1),
				Value: []byte("Om"),
			},
			wantErr: ErrKeyTooLarge,
		},
		{
			name: "value exactly 16 MiB",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("large"),
				Value: make([]byte, maxValueSize),
			},
			wantErr: nil,
		},
		{
			name: "value larger than 16 MiB",
			record: Record{
				Type:  RecordPut,
				Key:   []byte("large"),
				Value: make([]byte, maxValueSize+1),
			},
			wantErr: ErrValueTooLarge,
		},
		{
			name: "DELETE with non-empty value",
			record: Record{
				Type:  RecordDelete,
				Key:   []byte("user:101"),
				Value: []byte("unexpected"),
			},
			wantErr: ErrDeleteWithValue,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateRecord(tc.record)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("validateRecord() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

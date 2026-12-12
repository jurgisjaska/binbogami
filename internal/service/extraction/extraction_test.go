package extraction

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api"
	receiptdb "github.com/jurgisjaska/binbogami/internal/database/receipt"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockReceiptRepo struct {
	receipts  map[uuid.UUID]*receiptdb.Receipt
	findErr   error
	updateErr error
	updates   []receiptdb.Receipt
}

func (m *mockReceiptRepo) Find(id uuid.UUID) (*receiptdb.Receipt, error) {
	if m.findErr != nil {
		return nil, m.findErr
	}
	r, ok := m.receipts[id]
	if !ok {
		return nil, errors.New("receipt not found")
	}
	copyEntity := *r
	return &copyEntity, nil
}

func (m *mockReceiptRepo) FindMany(_ *api.Request) (*receiptdb.Receipts, int, error) {
	return &receiptdb.Receipts{}, 0, nil
}

func (m *mockReceiptRepo) Create(r *receiptdb.Receipt) error {
	if m.receipts == nil {
		m.receipts = map[uuid.UUID]*receiptdb.Receipt{}
	}
	copyEntity := *r
	m.receipts[r.ID] = &copyEntity
	return nil
}

func (m *mockReceiptRepo) Update(r *receiptdb.Receipt) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	copyEntity := *r
	m.updates = append(m.updates, copyEntity)
	if m.receipts != nil {
		m.receipts[r.ID] = &copyEntity
	}
	return nil
}

type mockStorage struct {
	data        []byte
	downloadErr error
	lastKey     string
}

func (m *mockStorage) Upload(_ context.Context, key string, _ io.Reader, _ string) (string, error) {
	return key, nil
}

func (m *mockStorage) Download(_ context.Context, key string) ([]byte, error) {
	m.lastKey = key
	if m.downloadErr != nil {
		return nil, m.downloadErr
	}
	return m.data, nil
}

func (m *mockStorage) Open(_ context.Context, key string) (*storage.Object, error) {
	m.lastKey = key
	if m.downloadErr != nil {
		return nil, m.downloadErr
	}
	return &storage.Object{
		Body:          io.NopCloser(bytes.NewReader(m.data)),
		ContentLength: int64(len(m.data)),
	}, nil
}

func (m *mockStorage) Delete(_ context.Context, _ string) error {
	return nil
}

type mockExtractor struct {
	text         string
	err          error
	called       bool
	lastData     []byte
	lastMimeType string
}

func (m *mockExtractor) Extract(_ context.Context, data []byte, mimeType string) (string, error) {
	m.called = true
	m.lastData = data
	m.lastMimeType = mimeType
	if m.err != nil {
		return "", m.err
	}
	return m.text, nil
}

func TestServiceProcess(t *testing.T) {
	ocrReceiptID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	aiReceiptID := uuid.MustParse("a0000000-0000-4000-8000-00000000000a")

	tests := []struct {
		name      string
		receiptID uuid.UUID
		processor string
		repo      *mockReceiptRepo
		store     *mockStorage
		ocrExt    *mockExtractor
		aiExt     *mockExtractor
		expectErr bool
		verify    func(t *testing.T, repo *mockReceiptRepo, store *mockStorage, ocrExt, aiExt *mockExtractor)
	}{
		{
			name:      "downloads image receipt, runs OCR extractor, and saves raw_data",
			receiptID: ocrReceiptID,
			processor: receiptdb.ProcessorOCR,
			repo: &mockReceiptRepo{
				receipts: map[uuid.UUID]*receiptdb.Receipt{
					ocrReceiptID: {
						ID:        ocrReceiptID,
						FilePath:  "receipts/2026/03/kgg6_dialer_parts_invoice.png",
						FileName:  "kgg6_dialer_parts_invoice.png",
						MimeType:  "image/png",
						Processor: receiptdb.ProcessorOCR,
						Status:    receiptdb.StatusPending,
					},
				},
			},
			store:  &mockStorage{data: []byte("png-bytes")},
			ocrExt: &mockExtractor{text: "SGC KGG6 DIALER PARTS - $12,716.23"},
			aiExt:  &mockExtractor{},
			verify: func(t *testing.T, repo *mockReceiptRepo, store *mockStorage, ocrExt, aiExt *mockExtractor) {
				assert.Equal(t, "receipts/2026/03/kgg6_dialer_parts_invoice.png", store.lastKey)
				assert.True(t, ocrExt.called)
				assert.False(t, aiExt.called)
				assert.Equal(t, []byte("png-bytes"), ocrExt.lastData)
				assert.Equal(t, "image/png", ocrExt.lastMimeType)

				require.Len(t, repo.updates, 2)
				assert.Equal(t, receiptdb.StatusProcessing, repo.updates[0].Status)
				assert.Equal(t, receiptdb.StatusDone, repo.updates[1].Status)
				assert.Equal(t, receiptdb.ProcessorOCR, repo.updates[1].Processor)
				require.NotNil(t, repo.updates[1].RawData)
				assert.Equal(t, "SGC KGG6 DIALER PARTS - $12,716.23", *repo.updates[1].RawData)
				assert.Nil(t, repo.updates[1].Error)
				assert.NotNil(t, repo.updates[1].ProcessedAt)
			},
		},
		{
			name:      "downloads PDF receipt, runs AI extractor, and saves raw_data",
			receiptID: aiReceiptID,
			processor: receiptdb.ProcessorAI,
			repo: &mockReceiptRepo{
				receipts: map[uuid.UUID]*receiptdb.Receipt{
					aiReceiptID: {
						ID:        aiReceiptID,
						FilePath:  "receipts/2026/03/iris_blade_second_replacement.pdf",
						FileName:  "iris_blade_second_replacement.pdf",
						MimeType:  "application/pdf",
						Processor: receiptdb.ProcessorAI,
						Status:    receiptdb.StatusPending,
					},
				},
			},
			store:  &mockStorage{data: []byte("%PDF-1.7 fake receipt")},
			ocrExt: &mockExtractor{},
			aiExt:  &mockExtractor{text: "SGC WORKSHOP - TITANIUM IRIS BLADE - $3,128.02"},
			verify: func(t *testing.T, repo *mockReceiptRepo, store *mockStorage, ocrExt, aiExt *mockExtractor) {
				assert.Equal(t, "receipts/2026/03/iris_blade_second_replacement.pdf", store.lastKey)
				assert.False(t, ocrExt.called)
				assert.True(t, aiExt.called)
				assert.Equal(t, []byte("%PDF-1.7 fake receipt"), aiExt.lastData)
				assert.Equal(t, "application/pdf", aiExt.lastMimeType)

				require.Len(t, repo.updates, 2)
				assert.Equal(t, receiptdb.StatusProcessing, repo.updates[0].Status)
				assert.Equal(t, receiptdb.StatusDone, repo.updates[1].Status)
				assert.Equal(t, receiptdb.ProcessorAI, repo.updates[1].Processor)
				require.NotNil(t, repo.updates[1].RawData)
				assert.Equal(t, "SGC WORKSHOP - TITANIUM IRIS BLADE - $3,128.02", *repo.updates[1].RawData)
				assert.Nil(t, repo.updates[1].Error)
				assert.NotNil(t, repo.updates[1].ProcessedAt)
			},
		},
		{
			name:      "nil receipt ID returns error",
			receiptID: uuid.Nil,
			processor: receiptdb.ProcessorOCR,
			repo:      &mockReceiptRepo{},
			store:     &mockStorage{},
			expectErr: true,
		},
		{
			name:      "missing receipt returns error",
			receiptID: ocrReceiptID,
			processor: receiptdb.ProcessorOCR,
			repo:      &mockReceiptRepo{receipts: map[uuid.UUID]*receiptdb.Receipt{}},
			store:     &mockStorage{},
			expectErr: true,
		},
		{
			name:      "unconfigured extractor marks receipt failed",
			receiptID: aiReceiptID,
			processor: receiptdb.ProcessorAI,
			repo: &mockReceiptRepo{
				receipts: map[uuid.UUID]*receiptdb.Receipt{
					aiReceiptID: {
						ID:        aiReceiptID,
						FilePath:  "receipts/2026/03/iris_blade_second_replacement.pdf",
						MimeType:  "application/pdf",
						Processor: receiptdb.ProcessorAI,
						Status:    receiptdb.StatusPending,
					},
				},
			},
			store:     &mockStorage{data: []byte("%PDF-1.7")},
			expectErr: true,
			verify: func(t *testing.T, repo *mockReceiptRepo, _ *mockStorage, _, _ *mockExtractor) {
				require.Len(t, repo.updates, 2)
				assert.Equal(t, receiptdb.StatusFailed, repo.updates[1].Status)
				require.NotNil(t, repo.updates[1].Error)
				assert.Contains(t, *repo.updates[1].Error, "not configured")
				assert.NotNil(t, repo.updates[1].ProcessedAt)
			},
		},
		{
			name:      "storage download error marks receipt failed",
			receiptID: ocrReceiptID,
			processor: receiptdb.ProcessorOCR,
			repo: &mockReceiptRepo{
				receipts: map[uuid.UUID]*receiptdb.Receipt{
					ocrReceiptID: {
						ID:       ocrReceiptID,
						FilePath: "receipts/2026/03/missing.png",
						MimeType: "image/png",
						Status:   receiptdb.StatusPending,
					},
				},
			},
			store:     &mockStorage{downloadErr: errors.New("seaweedfs object missing")},
			ocrExt:    &mockExtractor{},
			expectErr: true,
			verify: func(t *testing.T, repo *mockReceiptRepo, _ *mockStorage, ocrExt, _ *mockExtractor) {
				assert.False(t, ocrExt.called)
				require.Len(t, repo.updates, 2)
				assert.Equal(t, receiptdb.StatusFailed, repo.updates[1].Status)
				require.NotNil(t, repo.updates[1].Error)
				assert.Equal(t, "seaweedfs object missing", *repo.updates[1].Error)
				assert.NotNil(t, repo.updates[1].ProcessedAt)
			},
		},
		{
			name:      "extractor failure marks receipt failed",
			receiptID: aiReceiptID,
			processor: receiptdb.ProcessorAI,
			repo: &mockReceiptRepo{
				receipts: map[uuid.UUID]*receiptdb.Receipt{
					aiReceiptID: {
						ID:        aiReceiptID,
						FilePath:  "receipts/2026/03/corrupt.pdf",
						MimeType:  "application/pdf",
						Processor: receiptdb.ProcessorAI,
						Status:    receiptdb.StatusPending,
					},
				},
			},
			store:     &mockStorage{data: []byte("corrupt")},
			aiExt:     &mockExtractor{err: errors.New("gemini api quota exceeded")},
			expectErr: true,
			verify: func(t *testing.T, repo *mockReceiptRepo, _ *mockStorage, _, aiExt *mockExtractor) {
				assert.True(t, aiExt.called)
				require.Len(t, repo.updates, 2)
				assert.Equal(t, receiptdb.StatusFailed, repo.updates[1].Status)
				require.NotNil(t, repo.updates[1].Error)
				assert.Equal(t, "gemini api quota exceeded", *repo.updates[1].Error)
				assert.NotNil(t, repo.updates[1].ProcessedAt)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extractors := map[string]Extractor{}
			if tt.ocrExt != nil {
				extractors[receiptdb.ProcessorOCR] = tt.ocrExt
			}
			if tt.aiExt != nil {
				extractors[receiptdb.ProcessorAI] = tt.aiExt
			}

			svc := &Service{
				receipts:   tt.repo,
				storage:    tt.store,
				extractors: extractors,
				auditlog:   slog.New(slog.DiscardHandler),
			}

			err := svc.Process(t.Context(), tt.receiptID, tt.processor)
			if tt.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			if tt.verify != nil {
				tt.verify(t, tt.repo, tt.store, tt.ocrExt, tt.aiExt)
			}
		})
	}
}

func TestCreateService_FiltersNilExtractors(t *testing.T) {
	svc := CreateService(nil, &mockStorage{}, slog.New(slog.DiscardHandler), map[string]Extractor{
		receiptdb.ProcessorOCR: &mockExtractor{},
		receiptdb.ProcessorAI:  nil,
	})
	require.NotNil(t, svc)
	assert.Contains(t, svc.extractors, receiptdb.ProcessorOCR)
	assert.NotContains(t, svc.extractors, receiptdb.ProcessorAI)
}

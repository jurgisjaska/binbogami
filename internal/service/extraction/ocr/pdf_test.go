package ocr

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClampPDFRenderDPI(t *testing.T) {
	tests := []struct {
		name      string
		widthPts  float64
		heightPts float64
		targetDPI int
		expected  int
	}{
		{
			name:      "standard A4 fits within max dimension at 300 DPI",
			widthPts:  595,
			heightPts: 842,
			targetDPI: 300,
			expected:  300,
		},
		{
			name:      "standard US Letter fits within max dimension at 300 DPI",
			widthPts:  612,
			heightPts: 792,
			targetDPI: 300,
			expected:  300,
		},
		{
			name:      "oversized page scales DPI down to stay within max dimension",
			widthPts:  1440,
			heightPts: 2880, // 40 inches -> 12000px at 300 DPI
			targetDPI: 300,
			expected:  102, // floor(4096 * 72 / 2880)
		},
		{
			name:      "extremely large page floors at minPDFRenderDPI",
			widthPts:  10000,
			heightPts: 10000,
			targetDPI: 300,
			expected:  minPDFRenderDPI,
		},
		{
			name:      "zero target DPI falls back to default",
			widthPts:  612,
			heightPts: 792,
			targetDPI: 0,
			expected:  defaultPDFRenderDPI,
		},
		{
			name:      "zero page dimensions keep target DPI",
			widthPts:  0,
			heightPts: 0,
			targetDPI: 250,
			expected:  250,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, clampPDFRenderDPI(tt.widthPts, tt.heightPts, tt.targetDPI))
		})
	}
}

func TestPDFRenderer_ValidationAndClose(t *testing.T) {
	t.Run("cancelled context returns error without initializing pool", func(t *testing.T) {
		r := createPDFRenderer()
		t.Cleanup(func() { assert.NoError(t, r.Close()) })

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		pages, err := r.RenderPages(ctx, []byte("%PDF-1.4"))
		assert.ErrorIs(t, err, context.Canceled)
		assert.Nil(t, pages)
		assert.Nil(t, r.pool)
	})

	t.Run("empty data returns error without initializing pool", func(t *testing.T) {
		r := createPDFRenderer()
		t.Cleanup(func() { assert.NoError(t, r.Close()) })

		pages, err := r.RenderPages(t.Context(), nil)
		assert.Error(t, err)
		assert.Nil(t, pages)
		assert.Nil(t, r.pool)
	})

	t.Run("close is idempotent and blocks further renders", func(t *testing.T) {
		r := createPDFRenderer()
		assert.NoError(t, r.Close())
		assert.NoError(t, r.Close())

		pages, err := r.RenderPages(t.Context(), []byte("%PDF-1.4"))
		assert.Error(t, err)
		assert.Nil(t, pages)
	})
}

func TestExtract_InvalidPDF(t *testing.T) {
	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	text, err := svc.Extract(t.Context(), []byte("%PDF-1.4\ncorrupted-stream"), "application/pdf")
	assert.Error(t, err)
	assert.NotContains(t, err.Error(), "PixImage is not set")
	assert.Empty(t, text)
}

func TestExtract_MultiPagePDF(t *testing.T) {
	pdfBytes := buildTestPDF(
		[]string{
			"SGC OFFWORLD REQUISITION",
			"LOCATION: CHEYENNE MOUNTAIN",
			"ITEM: NAQUADAH GENERATOR",
		},
		[]string{
			"PAGE TWO APPROVAL",
			"COMMANDER: GENERAL HAMMOND",
			"DESTINATION: ABYDOS OUTPOST",
		},
	)

	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	// Also verify automatic PDF detection when mimeType is omitted.
	text, err := svc.Extract(t.Context(), pdfBytes, "")
	require.NoError(t, err)
	assert.NotEmpty(t, text)

	tests := []struct {
		name    string
		keyword string
	}{
		{name: "page 1 header", keyword: "SGC OFFWORLD"},
		{name: "page 1 location", keyword: "CHEYENNE"},
		{name: "page 1 item", keyword: "NAQUADAH"},
		{name: "page 2 header", keyword: "PAGE TWO"},
		{name: "page 2 approver", keyword: "HAMMOND"},
		{name: "page 2 destination", keyword: "ABYDOS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, text, tt.keyword)
		})
	}
}

// buildTestPDF constructs a minimal valid multi-page PDF 1.4 document with
// Helvetica text lines on each page for deterministic OCR integration testing.
func buildTestPDF(pages ...[]string) []byte {
	var buf bytes.Buffer
	var offsets []int

	writeObj := func(id int, body string) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	buf.WriteString("%PDF-1.4\n")

	// Object 1: Catalog, Object 2: Pages, Object 3: Font (Helvetica).
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	kids := make([]string, len(pages))
	for i := range pages {
		pageObjID := 4 + i*2
		kids[i] = fmt.Sprintf("%d 0 R", pageObjID)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	for i, lines := range pages {
		pageObjID := 4 + i*2
		contentObjID := pageObjID + 1

		var stream bytes.Buffer
		stream.WriteString("BT\n/F1 18 Tf\n72 720 Td\n26 TL\n")
		for idx, line := range lines {
			escaped := strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(line)
			if idx == 0 {
				fmt.Fprintf(&stream, "(%s) Tj\n", escaped)
			} else {
				fmt.Fprintf(&stream, "T* (%s) Tj\n", escaped)
			}
		}
		stream.WriteString("ET\n")

		writeObj(pageObjID, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>",
			contentObjID,
		))
		writeObj(contentObjID, fmt.Sprintf(
			"<< /Length %d >>\nstream\n%sendstream",
			stream.Len(), stream.String(),
		))
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(offsets)+1)
	buf.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefPos)

	return buf.Bytes()
}

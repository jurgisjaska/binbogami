package ocr

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixtureDir is the path to the pre-rendered SGC test images relative to the
// repository root.  Tests are run from their package directory, so we walk up
// four levels (ocr → extraction → service → internal → repo root).
const fixtureDir = "../../../../var/images"

// ---------------------------------------------------------------------------
// Unit tests — no Tesseract subprocess involved.
// ---------------------------------------------------------------------------

func TestCreateTesseract(t *testing.T) {
	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	assert.NotNil(t, svc.client)
	assert.Equal(t, []string{"lit", "eng"}, svc.client.Languages)
	assert.Equal(t, "4", svc.client.Variables["tessedit_pageseg_mode"])
	assert.Equal(t, "1", svc.client.Variables["preserve_interword_spaces"])
	assert.Equal(t, "300", svc.client.Variables["user_defined_dpi"])

	// Cleanup must not error.
	assert.NoError(t, svc.Close())
}

func TestClose(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "close fresh client"},
		{name: "close second fresh client"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := CreateTesseract(slog.New(slog.DiscardHandler))
			require.NotNil(t, svc)
			assert.NoError(t, svc.Close())
		})
	}
}

func TestExtract_Validation(t *testing.T) {
	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	t.Run("empty data returns error", func(t *testing.T) {
		text, err := svc.Extract(t.Context(), nil, "image/png")
		assert.Error(t, err)
		assert.Empty(t, text)
	})

	t.Run("cancelled context returns error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		text, err := svc.Extract(ctx, []byte("png"), "image/png")
		assert.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, text)
	})

	t.Run("invalid image bytes return error", func(t *testing.T) {
		text, err := svc.Extract(t.Context(), []byte("not-a-valid-image"), "image/png")
		assert.Error(t, err)
		assert.NotContains(t, err.Error(), "PixImage is not set")
		assert.Empty(t, text)
	})

	t.Run("malformed png header returns error", func(t *testing.T) {
		corruptPNG := []byte("\x89PNG\r\n\x1a\nnot-valid-ihdr-data")
		text, err := svc.Extract(t.Context(), corruptPNG, "image/png")
		assert.Error(t, err)
		assert.NotContains(t, err.Error(), "PixImage is not set")
		assert.Empty(t, text)
	})

	t.Run("extract after close returns error cleanly", func(t *testing.T) {
		closedSvc := CreateTesseract(slog.New(slog.DiscardHandler))
		require.NoError(t, closedSvc.Close())
		require.NoError(t, closedSvc.Close()) // idempotent close

		text, err := closedSvc.Extract(t.Context(), encodeTinyPNG(t), "image/png")
		assert.Error(t, err)
		assert.Empty(t, text)
	})
}

func TestIsPDF(t *testing.T) {
	tests := []struct {
		name         string
		mimeType     string
		detectedMime string
		expected     bool
	}{
		{name: "explicit application/pdf", mimeType: "application/pdf", detectedMime: "application/octet-stream", expected: true},
		{name: "uppercase with whitespace", mimeType: "  APPLICATION/PDF  ", detectedMime: "text/plain", expected: true},
		{name: "detected pdf with empty mimeType", mimeType: "", detectedMime: "application/pdf", expected: true},
		{name: "png image", mimeType: "image/png", detectedMime: "image/png", expected: false},
		{name: "jpeg image", mimeType: "image/jpeg", detectedMime: "image/jpeg", expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, isPDF(tt.mimeType, tt.detectedMime))
		})
	}
}

func TestValidateImageBytes(t *testing.T) {
	validPNG := encodeTinyPNG(t)

	var jpegBuf bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpegBuf, tinyRGBA(), nil))

	var gifBuf bytes.Buffer
	require.NoError(t, gif.Encode(&gifBuf, tinyRGBA(), nil))

	tests := []struct {
		name         string
		data         []byte
		detectedMime string
		wantErr      bool
	}{
		{name: "plain text rejected", data: []byte("hello"), detectedMime: "text/plain; charset=utf-8", wantErr: true},
		{name: "octet stream rejected", data: []byte{0x00, 0x01, 0x02}, detectedMime: "application/octet-stream", wantErr: true},
		{name: "malformed png rejected", data: []byte("\x89PNG\r\n\x1a\nbad"), detectedMime: "image/png", wantErr: true},
		{name: "malformed jpeg rejected", data: []byte("\xff\xd8\xff\xe0bad"), detectedMime: "image/jpeg", wantErr: true},
		{name: "malformed gif rejected", data: []byte("GIF89abad"), detectedMime: "image/gif", wantErr: true},
		{name: "valid png accepted", data: validPNG, detectedMime: "image/png", wantErr: false},
		{name: "valid jpeg accepted", data: jpegBuf.Bytes(), detectedMime: "image/jpeg", wantErr: false},
		{name: "valid gif accepted", data: gifBuf.Bytes(), detectedMime: "image/gif", wantErr: false},
		{name: "webp accepted by prefix", data: []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), detectedMime: "image/webp", wantErr: false},
		{name: "bmp accepted by prefix", data: []byte("BM\x00\x00"), detectedMime: "image/bmp", wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateImageBytes(tt.data, tt.detectedMime)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

type mockPDFRenderer struct {
	pages  [][]byte
	err    error
	closed bool
}

func (m *mockPDFRenderer) RenderPages(_ context.Context, _ []byte) ([][]byte, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.pages, nil
}

func (m *mockPDFRenderer) Close() error {
	m.closed = true
	return nil
}

func TestExtract_PDFOrchestration(t *testing.T) {
	t.Run("nil pdf renderer returns error", func(t *testing.T) {
		svc := CreateTesseract(slog.New(slog.DiscardHandler))
		svc.pdf = nil
		t.Cleanup(func() { assert.NoError(t, svc.Close()) })

		text, err := svc.Extract(t.Context(), []byte("%PDF-1.4"), "application/pdf")
		assert.Error(t, err)
		assert.Empty(t, text)
	})

	t.Run("renderer error is returned", func(t *testing.T) {
		svc := CreateTesseract(slog.New(slog.DiscardHandler))
		mock := &mockPDFRenderer{err: errors.New("pdfium failed")}
		svc.pdf = mock
		t.Cleanup(func() {
			assert.NoError(t, svc.Close())
			assert.True(t, mock.closed)
		})

		text, err := svc.Extract(t.Context(), []byte("%PDF-1.4"), "application/pdf")
		assert.ErrorContains(t, err, "pdfium failed")
		assert.Empty(t, text)
	})

	t.Run("empty rendered pages returns error", func(t *testing.T) {
		svc := CreateTesseract(slog.New(slog.DiscardHandler))
		svc.pdf = &mockPDFRenderer{pages: nil}
		t.Cleanup(func() { assert.NoError(t, svc.Close()) })

		text, err := svc.Extract(t.Context(), []byte("%PDF-1.4"), "application/pdf")
		assert.Error(t, err)
		assert.Empty(t, text)
	})
}

func tinyRGBA() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.White)
		}
	}
	return img
}

func encodeTinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, tinyRGBA()))
	return buf.Bytes()
}

// ---------------------------------------------------------------------------
// Integration tests — require a real Tesseract binary and the SGC fixture
// images produced by var/scripts/generate_ocr_fixtures.go.
// ---------------------------------------------------------------------------

func TestExtract_MissionReport(t *testing.T) {
	path := fixtureDir + "/sg1_mission_report.png"
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("fixture not found (%s) — run: go run var/scripts/generate_ocr_fixtures.go", path)
	}
	require.NoError(t, err)

	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	text, err := svc.Extract(t.Context(), data, "image/png")
	require.NoError(t, err)
	assert.NotEmpty(t, text)

	// Keywords are chosen to survive the predictable substitutions that
	// Tesseract 5 makes when reading the 5×7 pixel-font fixtures
	// (e.g. digit confusions 0→6, letter confusions N→W).
	tests := []struct {
		name    string
		keyword string
	}{
		{name: "document title", keyword: "MISSION REPORT"},
		{name: "classification label", keyword: "TOP SECRET"},
		{name: "organization acronym", keyword: "SGC"},
		{name: "mission designation", keyword: "SG-1"},
		{name: "team leader title", keyword: "Colonel"},
		{name: "archaeologist name", keyword: "Jackson"},
		{name: "astrophysicist name", keyword: "Carter"},
		{name: "jaffa advisor name", keyword: "Teal"},
		{name: "mission status", keyword: "SUCCESS"},
		{name: "approver name", keyword: "Hammond"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.True(
				t,
				strings.Contains(text, tt.keyword),
				"expected extracted text to contain %q\ngot:\n%s", tt.keyword, text,
			)
		})
	}
}

func TestExtract_ExpenseReport(t *testing.T) {
	path := fixtureDir + "/sg1_expense_report.png"
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("fixture not found (%s) — run: go run var/scripts/generate_ocr_fixtures.go", path)
	}
	require.NoError(t, err)

	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	text, err := svc.Extract(t.Context(), data, "image/png")
	require.NoError(t, err)
	assert.NotEmpty(t, text)

	tests := []struct {
		name    string
		keyword string
	}{
		{name: "organization title", keyword: "STARGATE COMMAND"},
		{name: "document title suffix", keyword: "REPORT"},
		{name: "document number prefix", keyword: "SGC-FIN"},
		{name: "submitter name", keyword: "Jackson"},
		{name: "first line item amount", keyword: "47.99"},
		{name: "net amount claimed", keyword: "378.24"},
		{name: "approver name", keyword: "Hammond"},
		{name: "finance reference prefix", keyword: "SGC-ACCTS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.True(
				t,
				strings.Contains(text, tt.keyword),
				"expected extracted text to contain %q\ngot:\n%s", tt.keyword, text,
			)
		})
	}
}

// TestExtract_MissionReportPDF verifies end-to-end PDF rasterization and OCR
// on the Stargate SG-1 mission report PDF fixture.
func TestExtract_MissionReportPDF(t *testing.T) {
	path := fixtureDir + "/sg1_mission_report.pdf"
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("fixture not found (%s) — run: go run var/scripts/generate_ocr_fixtures.go", path)
	}
	require.NoError(t, err)

	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	text, err := svc.Extract(t.Context(), data, "application/pdf")
	require.NoError(t, err)
	assert.NotEmpty(t, text)

	tests := []struct {
		name    string
		keyword string
	}{
		{name: "document title", keyword: "MISSION REPORT"},
		{name: "classification label", keyword: "TOP SECRET"},
		{name: "document number", keyword: "SGC-2000-0472"},
		{name: "mission designation", keyword: "SG-1"},
		{name: "archaeologist name", keyword: "Jackson"},
		{name: "astrophysicist name", keyword: "Carter"},
		{name: "mission status", keyword: "SUCCESS"},
		{name: "approver name", keyword: "Hammond"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.True(
				t,
				strings.Contains(text, tt.keyword),
				"expected extracted text to contain %q\ngot:\n%s", tt.keyword, text,
			)
		})
	}
}

// TestExtract_ReuseClient verifies that the same Tesseract client can process
// multiple images and PDFs sequentially, including recovering cleanly after
// invalid payloads.
func TestExtract_ReuseClient(t *testing.T) {
	fixtures := []struct {
		name     string
		path     string
		mimeType string
	}{
		{name: "mission report png", path: fixtureDir + "/sg1_mission_report.png", mimeType: "image/png"},
		{name: "mission report pdf", path: fixtureDir + "/sg1_mission_report.pdf", mimeType: "application/pdf"},
		{name: "expense report png", path: fixtureDir + "/sg1_expense_report.png", mimeType: "image/png"},
	}

	// Skip if no fixture exists.
	anyFound := false
	for _, f := range fixtures {
		if _, err := os.Stat(f.path); err == nil {
			anyFound = true
			break
		}
	}
	if !anyFound {
		t.Skip("no fixtures found — run: go run var/scripts/generate_ocr_fixtures.go")
	}

	svc := CreateTesseract(slog.New(slog.DiscardHandler))
	require.NotNil(t, svc)
	t.Cleanup(func() { assert.NoError(t, svc.Close()) })

	for i, f := range fixtures {
		data, err := os.ReadFile(f.path)
		if errors.Is(err, os.ErrNotExist) {
			t.Logf("skipping %s (file not found)", f.name)
			continue
		}
		require.NoError(t, err)

		t.Run(f.name, func(t *testing.T) {
			text, err := svc.Extract(t.Context(), data, f.mimeType)
			assert.NoError(t, err)
			assert.NotEmpty(t, text)
		})

		// Verify that an invalid payload after a successful extraction returns an
		// error rather than silently returning empty text from a reused client.
		if i == 0 {
			t.Run("invalid image after valid extraction returns error", func(t *testing.T) {
				text, err := svc.Extract(t.Context(), []byte("not-a-valid-image"), "image/png")
				assert.Error(t, err)
				assert.Empty(t, text)
			})
		}
	}
}

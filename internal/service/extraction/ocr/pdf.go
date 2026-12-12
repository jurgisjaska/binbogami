package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"sync"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
)

const (
	pdfMimeType           = "application/pdf"
	defaultPDFRenderDPI   = 300
	minPDFRenderDPI       = 72
	maxPDFRenderDimension = 4096
)

type pdfRenderer interface {
	RenderPages(ctx context.Context, data []byte) ([][]byte, error)
	Close() error
}

// pdfiumRenderer converts PDF pages into PNG images using an in-process
// PDFium WebAssembly pool initialized lazily on first use.
type pdfiumRenderer struct {
	mu     sync.Mutex
	pool   pdfium.Pool
	closed bool
	dpi    int
}

func createPDFRenderer() *pdfiumRenderer {
	return &pdfiumRenderer{
		dpi: defaultPDFRenderDPI,
	}
}

func (r *pdfiumRenderer) getPool() (pdfium.Pool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil, errors.New("pdf renderer is closed")
	}
	if r.pool != nil {
		return r.pool, nil
	}

	pool, err := webassembly.Init(webassembly.Config{
		MinIdle:  1,
		MaxIdle:  1,
		MaxTotal: 1,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize pdfium renderer: %w", err)
	}

	r.pool = pool
	return r.pool, nil
}

// RenderPages rasterizes every page of a PDF document into PNG-encoded grayscale images.
func (r *pdfiumRenderer) RenderPages(ctx context.Context, data []byte) ([][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("pdf data is empty")
	}

	pool, err := r.getPool()
	if err != nil {
		return nil, err
	}

	instance, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire pdfium instance: %w", err)
	}
	defer func() { _ = instance.Close() }()

	doc, err := instance.OpenDocument(&requests.OpenDocument{
		File: &data,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open pdf document: %w", err)
	}
	defer func() {
		_, _ = instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{
			Document: doc.Document,
		})
	}()

	pageCountResp, err := instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{
		Document: doc.Document,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get pdf page count: %w", err)
	}
	if pageCountResp.PageCount <= 0 {
		return nil, errors.New("pdf document has no pages")
	}

	pages := make([][]byte, 0, pageCountResp.PageCount)
	for i := range pageCountResp.PageCount {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		dpi := r.effectiveDPI(instance, doc.Document, i)
		pagePNG, err := renderPDFPageToPNG(instance, doc.Document, i, dpi)
		if err != nil {
			return nil, err
		}
		pages = append(pages, pagePNG)
	}

	return pages, nil
}

func (r *pdfiumRenderer) effectiveDPI(instance pdfium.Pdfium, doc references.FPDF_DOCUMENT, pageIndex int) int {
	targetDPI := r.dpi
	if targetDPI <= 0 {
		targetDPI = defaultPDFRenderDPI
	}

	sizeResp, err := instance.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{
		Document: doc,
		Index:    pageIndex,
	})
	if err != nil {
		return targetDPI
	}

	return clampPDFRenderDPI(sizeResp.Width, sizeResp.Height, targetDPI)
}

func clampPDFRenderDPI(widthPts, heightPts float64, targetDPI int) int {
	if targetDPI <= 0 {
		targetDPI = defaultPDFRenderDPI
	}

	maxPts := max(widthPts, heightPts)
	if maxPts <= 0 {
		return targetDPI
	}

	if maxPts*float64(targetDPI)/72.0 <= float64(maxPDFRenderDimension) {
		return targetDPI
	}

	clamped := int(float64(maxPDFRenderDimension) * 72.0 / maxPts)
	return max(minPDFRenderDPI, clamped)
}

func renderPDFPageToPNG(instance pdfium.Pdfium, doc references.FPDF_DOCUMENT, pageIndex, dpi int) ([]byte, error) {
	pageRender, err := instance.RenderPageInDPI(&requests.RenderPageInDPI{
		DPI:         dpi,
		ImageFormat: requests.RenderImageFormatGrayscale,
		Page: requests.Page{
			ByIndex: &requests.PageByIndex{
				Document: doc,
				Index:    pageIndex,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to render pdf page %d: %w", pageIndex+1, err)
	}
	defer pageRender.Cleanup()

	if pageRender.Result.RenderedImage == nil {
		return nil, fmt.Errorf("pdf page %d rendered an empty image", pageIndex+1)
	}

	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, pageRender.Result.RenderedImage); err != nil {
		return nil, fmt.Errorf("failed to encode pdf page %d as png: %w", pageIndex+1, err)
	}

	return buf.Bytes(), nil
}

// Close releases the underlying PDFium WebAssembly pool if it has been initialized.
func (r *pdfiumRenderer) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil
	}
	r.closed = true

	if r.pool != nil {
		err := r.pool.Close()
		r.pool = nil
		return err
	}

	return nil
}

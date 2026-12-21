package handlers

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"

	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
)

type schoolBrand struct {
	Name, Level, Location, Contact, Logo string
}

func nonEmptyStrings(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (h *Apiconfig) loadSchoolBrand(ctx context.Context, school uuid.UUID) schoolBrand {
	var b schoolBrand
	_ = h.DBConn.QueryRowContext(ctx, `SELECT name, level, location, contact, logo FROM schools WHERE id=$1`, school).
		Scan(&b.Name, &b.Level, &b.Location, &b.Contact, &b.Logo)
	return b
}

// addPDFLogo draws the school logo (data URL) at x,y with the given width.
// SVG logos are not supported by the PDF library, so they return false and
// callers draw a letter placeholder instead.
func addPDFLogo(pdf *gofpdf.Fpdf, logo string, x, y, width float64) bool {
	logo = strings.TrimSpace(logo)
	if !strings.HasPrefix(logo, "data:image/") {
		return false
	}
	comma := strings.Index(logo, ",")
	if comma < 0 {
		return false
	}
	header := strings.ToLower(logo[:comma])
	imageType := ""
	switch {
	case strings.Contains(header, "image/png"):
		imageType = "PNG"
	case strings.Contains(header, "image/jpeg"), strings.Contains(header, "image/jpg"):
		imageType = "JPG"
	case strings.Contains(header, "image/gif"):
		imageType = "GIF"
	default:
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(logo[comma+1:]))
	if err != nil || len(raw) == 0 {
		return false
	}
	opts := gofpdf.ImageOptions{ImageType: imageType}
	info := pdf.RegisterImageOptionsReader("school-logo", opts, bytes.NewReader(raw))
	if info == nil || info.Width() <= 0 || info.Height() <= 0 {
		return false
	}
	pdf.ImageOptions("school-logo", x, y, width, 0, false, opts, 0, "")
	return true
}

package forum

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"forumapp/internal/assert"

	"golang.org/x/image/draw"
)

const (
	MaxImageBytes = 5 << 20
	maxPixels     = 16_000_000
	thumbnailSide = 256
)

var (
	ErrInvalidLink  = errors.New("enter an HTTP or HTTPS link without credentials")
	ErrInvalidImage = errors.New("choose a JPEG or PNG up to 5 MiB and 16 megapixels")
)

// A regular post has neither component. Lists never load the image bytes.
type Media struct {
	Link      string
	ImageHash string
}

type PostImages struct {
	Original, Thumbnail []byte
}

type PostDraft struct {
	Title, Body, Slug, Link string
	Tags                    []string
	Image                   []byte
}

func (d PostDraft) prepare() (Content, PostImages, error) {
	c := Content{Title: d.Title, Body: d.Body, Slug: d.Slug, Tags: d.Tags}
	var images PostImages
	if !validText(c.Title, maxTitleBytes) || !validTags(c.Tags) ||
		len(c.Slug) > maxSlugBytes || !utf8.ValidString(c.Slug) {
		return c, images, ErrInvalidInput
	}
	if d.Link != "" && (d.Image != nil || !validLink(d.Link)) {
		return c, images, ErrInvalidLink
	}
	c.Link = d.Link
	if d.Image != nil {
		preview, err := thumbnail(d.Image)
		if err != nil {
			return c, images, err
		}
		images = PostImages{Original: d.Image, Thumbnail: preview}
		c.ImageHash = digest(d.Image)
	}
	if !c.validBody() {
		return c, images, ErrInvalidInput
	}
	return c, images, nil
}

func (c Content) validBody() bool {
	return c.Body == "" && c.Media != (Media{}) || validText(c.Body, maxPostBytes)
}

func validLink(link string) bool {
	if !validText(link, 2048) || strings.IndexFunc(link, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") &&
		u.Hostname() != "" && u.User == nil
}

func (m Media) validMedia() bool {
	if m.ImageHash == "" {
		return m.Link == "" || validLink(m.Link)
	}
	if m.Link != "" || len(m.ImageHash) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(m.ImageHash)
	return err == nil
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func thumbnail(data []byte) ([]byte, error) {
	if len(data) > MaxImageBytes {
		return nil, ErrInvalidImage
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "jpeg" && kind != "png") || cfg.Height < 1 ||
		cfg.Width < 1 || cfg.Width > maxPixels/cfg.Height {
		return nil, ErrInvalidImage
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalidImage
	}
	side := max(thumbnailSide, cfg.Height, cfg.Width)
	w := max(1, int(int64(cfg.Width)*thumbnailSide/int64(side)))
	h := max(1, int(int64(cfg.Height)*thumbnailSide/int64(side)))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (s Systems) PostImage(id PostID, preview bool) ([]byte, error) {
	p, version, err := s.loadPost(id)
	if err != nil {
		return nil, err
	}
	if p.ImageHash == "" {
		return nil, ErrNotFound
	}
	data, err := s.repo.LoadImage(id, version, preview)
	if err != nil {
		return nil, err
	}
	if !assert.Check(s.ctx, len(data) > 0 && len(data) <= MaxImageBytes, "bounded image") ||
		!assert.Check(s.ctx, preview || digest(data) == p.ImageHash, "image matches post") {
		return nil, assert.ErrInvariant
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if !assert.Check(s.ctx, err == nil && (kind == "jpeg" || kind == "png"), "image format") ||
		!assert.Check(s.ctx, !preview || max(cfg.Width, cfg.Height) <= thumbnailSide,
			"thumbnail fits preview") {
		return nil, assert.ErrInvariant
	}
	return data, nil
}

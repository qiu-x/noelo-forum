package storage

import (
	"context"
	"errors"
	"io"
	"net/http"

	"forumapp/forum"

	"github.com/go-kivik/kivik/v4"
)

// Inline attachments commit with the document. Normal reads only return stubs.
type attachment struct {
	ContentType string `json:"content_type"` //nolint:tagliatelle // CouchDB attachment metadata.
	Data        []byte `json:"data"`
}

func attachments(images forum.PostImages) map[string]attachment {
	if images.Original == nil {
		return nil
	}
	return map[string]attachment{
		"image":     {ContentType: http.DetectContentType(images.Original), Data: images.Original},
		"thumbnail": {ContentType: "image/png", Data: images.Thumbnail},
	}
}

func (tx *repository) LoadImage(
	id forum.PostID, version forum.Version, thumbnail bool,
) ([]byte, error) {
	name := "image"
	limit := int64(forum.MaxImageBytes)
	if thumbnail {
		name = "thumbnail"
		limit = 512 << 10
	}
	ctx := context.WithValue(tx.ctx, responseBudget{}, limit)
	a, err := tx.db.GetAttachment(ctx, string(id), name, kivik.Rev(string(version)))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(a.Content)
	return data, errors.Join(err, a.Content.Close())
}

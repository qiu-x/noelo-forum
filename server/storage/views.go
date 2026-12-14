package storage

import (
	"context"
	"maps"
	"net/http"

	"forumapp/forum"

	"github.com/go-kivik/kivik/v4"
)

const design = "noelo"

type view struct {
	Map    string `json:"map"`
	Reduce string `json:"reduce,omitempty"`
}

type designDoc struct {
	Rev   string          `json:"_rev,omitempty"` //nolint:tagliatelle // CouchDB revision.
	Views map[string]view `json:"views"`
}

func (s *Store) installViews(ctx context.Context) error {
	const id = "_design/" + design
	const writeAttempts = 3
	views := forumViews()
	for range writeAttempts {
		var doc designDoc
		err := s.db.Get(ctx, id).ScanDoc(&doc)
		if err != nil && kivik.HTTPStatus(err) != http.StatusNotFound {
			return err
		}
		if maps.Equal(doc.Views, views) {
			return nil
		}
		doc.Views = views
		_, err = s.db.Put(ctx, id, doc)
		if kivik.HTTPStatus(err) != http.StatusConflict {
			return err
		}
	}
	return forum.ErrConflict
}

// A vote or comment commits in one document. Rebuilding the views from those
// documents gives the same totals, even after a crash or a lost write response.
func forumViews() map[string]view {
	return map[string]view{
		"posts": {Map: `function(d) {
			if (d.docType !== 'post') return;
			var at = Date.parse(d.createdAt);
			var summary = {authorId:d.authorId, createdAt:d.createdAt, title:d.title, tags:d.tags};
			summary.link = d.link;
			summary.imageHash = d.imageHash;
			emit(d._id, summary);
			[''].concat(d.tags || []).forEach(function(tag) {
				emit(['', tag, at], summary);
				emit([d.authorId, tag, at], summary);
			});
		}`},
		"active": {Map: `function(d) {
			if (d.docType === 'post') emit(Date.parse(d.updatedAt), d._id);
			if (d.docType === 'comment') emit(Date.parse(d.createdAt), d.postId);
			if (d.docType === 'vote') {
				var post = d.resource.Kind === 'post' ? d.resource.ID : d.resource.ParentPost;
				emit(Date.parse(d.updatedAt), post);
			}
		}`},
		"comments": {Map: `function(d) {
			if (d.docType === 'comment') emit([d.postId, Date.parse(d.createdAt)], null);
		}`},
		"totals": {Reduce: "_sum", Map: `function(d) {
			if (d.docType === 'post') emit(d._id, [0, 0, 0, 0]);
			if (d.docType === 'comment') emit(d.postId, [0, 0, 1, 0]);
			if (d.docType === 'vote' && d.resource.Kind === 'post') {
				var valid = d._id === 'vote:' + d.userId + ':' + d.resource.ID &&
					(d.direction === 0 || d.direction === 1 || d.direction === 2);
				var counts = [d.direction === 1 ? 1 : 0, d.direction === 2 ? 1 : 0,
					0, valid ? 0 : 1];
				emit(d.resource.ID, counts);
				emit(d._id, counts);
			}
		}`},
	}
}

package storage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"syscall"
	"time"

	"forumapp/forum"
	"forumapp/internal/assert"

	"github.com/go-kivik/kivik/v4"
	"github.com/go-kivik/kivik/v4/couchdb"
	"github.com/go-kivik/kivik/v4/couchdb/chttp"
)

type Store struct {
	db *kivik.DB
}

type boundedTransport struct{ http.RoundTripper }

type responseBudget struct{}

func (t boundedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := t.RoundTripper.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	// Limit decompressed bytes before the JSON decoder allocates a row.
	limitBytes, ok := r.Context().Value(responseBudget{}).(int64)
	if !ok {
		limitBytes = 1 << 20
	}
	response.Body = http.MaxBytesReader(nil, response.Body, limitBytes)
	return response, nil
}

func ConnectCouchDB(
	ctx context.Context, dsn, name, user, password string, provision bool,
) (*Store, error) {
	u, err := url.Parse(dsn)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || name == "" {
		return nil, fmt.Errorf("CouchDB configuration: %w", forum.ErrInvalidInput)
	}
	if u.User != nil {
		user = u.User.Username()
		password, _ = u.User.Password()
		u.User = nil
	}
	httpClient := &http.Client{
		Timeout: 5 * time.Second, Transport: boundedTransport{http.DefaultTransport},
	}
	client, err := kivik.New("couch", u.String(), couchdb.BasicAuth(user, password),
		couchdb.OptionHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	s := &Store{db: client.DB(name)}
	if err := s.prepare(ctx, provision); err != nil {
		return nil, errors.Join(err, client.Close())
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Client().Close() }

func (s *Store) With(ctx context.Context) forum.Repository {
	return &repository{Store: s, ctx: ctx}
}

func (s *Store) prepare(ctx context.Context, provision bool) error {
	client := s.db.Client()
	exists, err := client.DBExists(ctx, s.db.Name())
	// Compose starts CouchDB first, but its HTTP listener may not be ready yet.
	for retry := 0; retry < 15 && errors.Is(err, syscall.ECONNREFUSED); retry++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
			exists, err = client.DBExists(ctx, s.db.Name())
		}
	}
	if err != nil {
		return err
	}
	if !exists {
		if !provision {
			return fmt.Errorf("database %q missing; check the volume or run -init-db: %w",
				s.db.Name(), forum.ErrNotFound)
		}
		err = client.CreateDB(ctx, s.db.Name())
		if err != nil && kivik.HTTPStatus(err) != http.StatusPreconditionFailed {
			return err
		}
	}
	return s.installViews(ctx)
}

type repository struct {
	*Store
	ctx context.Context
}

func (doc *baseDoc) metadata() *baseDoc { return doc }

type document interface{ metadata() *baseDoc }

func (tx *repository) get(kind, id string, doc document) error {
	if !forum.ValidID(kind, id) {
		return forum.ErrInvalidInput
	}
	err := tx.db.Get(tx.ctx, id).ScanDoc(doc)
	// CouchDB also returns 404 when the database itself is missing.
	var response *chttp.HTTPError
	if errors.As(err, &response) && response.HTTPStatus() == http.StatusNotFound &&
		(response.Reason == "missing" || response.Reason == "deleted") {
		return forum.ErrNotFound
	}
	if err != nil {
		return err
	}
	meta := doc.metadata()
	if !assert.Check(tx.ctx, meta.Type == kind, "document has the requested type") ||
		!assert.Check(tx.ctx, meta.ID == id, "document has the requested ID") ||
		!assert.Check(tx.ctx, meta.Rev != "", "stored document has a revision") {
		return assert.ErrInvariant
	}
	return nil
}

func (tx *repository) put(doc document) error {
	meta := doc.metadata()
	if !assert.Check(tx.ctx, forum.ValidID(meta.Type, meta.ID), "write ID matches type") {
		return assert.ErrInvariant
	}
	rev, err := tx.db.Put(tx.ctx, meta.ID, doc)
	if kivik.HTTPStatus(err) == http.StatusConflict {
		return forum.ErrConflict
	}
	if err != nil {
		return err
	}
	if !assert.Check(tx.ctx, rev != "", "successful write returns a revision") ||
		!assert.Check(tx.ctx, rev != meta.Rev, "successful write advances revision") {
		return assert.ErrInvariant
	}
	return nil
}

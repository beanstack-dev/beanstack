package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type image struct {
	base

	sha256 string

	_type string

	name        *string
	description *string

	size uint64
}

func scanImage(values []any) (*image, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	sha256 := values[idx.Next()].(string)

	_type := values[idx.Next()].(string)

	name := scanNullable[string](values[idx.Next()])
	description := scanNullable[string](values[idx.Next()])

	size, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing size: %w", err)
	}

	return &image{
		base: base{
			id:      id,
			version: int(version),
		},
		sha256:      sha256,
		_type:       _type,
		name:        name,
		description: description,
		size:        uint64(size),
	}, nil
}

func scanNullable[T any](v any) *T {
	if v == nil {
		return nil
	}

	vAsT := v.(T)
	return &vAsT
}

func mapImage(i *repositories.Image) *image {
	return &image{
		base:        mapBase(i.Base),
		sha256:      i.GetSha256(),
		_type:       string(i.GetType()),
		name:        i.GetName(),
		description: i.GetDescription(),
		size:        i.GetSize(),
	}
}

func (i *image) Map() *repositories.Image {
	return repositories.NewImageFromDb(
		i.sha256,
		repositories.ImageType(i._type),
		i.name,
		i.description,
		i.size,
		i.MapBase(),
	)
}

type ImageRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteImageRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *ImageRepository {
	return &ImageRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *ImageRepository) selectQuery(filter *repositories.ImageFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"sha256",
		"type",
		"name",
		"description",
		"size",
	).From("images")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasIdentifier() {
		s.Where(s.Or(s.Equal("name", filter.GetIdentifier()), s.Equal("sha256", strings.ToLower(filter.GetIdentifier()))))
	}

	return s
}

func (r *ImageRepository) Any(ctx context.Context, filter *repositories.ImageFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrImageNotFound) {
		return false, nil
	}

	return true, err
}

func (r *ImageRepository) FirstOrNil(ctx context.Context, filter *repositories.ImageFilter) (*repositories.Image, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrImageNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *ImageRepository) First(ctx context.Context, filter *repositories.ImageFilter) (*repositories.Image, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrImageNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrImageNotFound
	}

	v, err := scanImage(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning image: %w", err)
	}

	return v.Map(), nil
}

func (r *ImageRepository) List(ctx context.Context, filter *repositories.ImageFilter) ([]*repositories.Image, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, nil
	}

	result := results[0]
	images := make([]*repositories.Image, 0, len(result.Values))
	for _, row := range result.Values {
		v, err := scanImage(row)
		if err != nil {
			return nil, fmt.Errorf("scaning image: %w", err)
		}
		images = append(images, v.Map())
	}

	return images, nil
}

func (r *ImageRepository) Insert(image *repositories.Image) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, image))
}

func (r *ImageRepository) CreateInsertStatement(image *repositories.Image) *rqlitehttp.SQLStatement {
	mapped := mapImage(image)

	s := sqlbuilder.InsertInto("images")
	s.Cols(
		"id",
		"version",
		"sha256",
		"type",
		"name",
		"description",
		"size",
	)
	s.Values(
		mapped.id,
		1,
		mapped.sha256,
		mapped._type,
		mapped.name,
		mapped.description,
		mapped.size,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	image.SetVersion(1)
	image.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *ImageRepository) Update(image *repositories.Image) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, image))
}

func (r *ImageRepository) CreateUpdateStatement(image *repositories.Image) (*rqlitehttp.SQLStatement, error) {
	if !image.HasChanges() {
		return nil, nil
	}

	mapped := mapImage(image)

	s := sqlbuilder.Update("images")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range image.GetChanges() {
		switch field {
		case repositories.ImageDescriptionChange:
			s.SetMore(s.Assign("description", mapped.description))

		case repositories.ImageNameChange:
			s.SetMore(s.Assign("name", mapped.name))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", mapped.version+1))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	image.SetVersion(mapped.version + 1)
	image.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *ImageRepository) Delete(image *repositories.Image) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, image))
}

func (r *ImageRepository) CreateDeleteStatement(image *repositories.Image) (*rqlitehttp.SQLStatement, error) {
	s := sqlbuilder.DeleteFrom("images")
	s.Where(s.Equal("id", image.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

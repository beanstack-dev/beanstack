package rqlite

import (
	"beanstack/internal/controlplane/repositories"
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
	arch  string

	name        *string
	description *string

	metadata *string

	initMode string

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
	arch := values[idx.Next()].(string)

	name := scanNullable[string](values[idx.Next()])
	description := scanNullable[string](values[idx.Next()])

	metadata := scanNullable[string](values[idx.Next()])

	initMode := values[idx.Next()].(string)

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
		arch:        arch,
		name:        name,
		description: description,
		metadata:    metadata,
		initMode:    initMode,
		size:        uint64(size),
	}, nil
}

func mapImage(i *repositories.Image) *image {
	return &image{
		base:        mapBase(i.Base),
		sha256:      i.GetSha256(),
		_type:       string(i.GetType()),
		arch:        string(i.GetArch()),
		name:        i.GetName(),
		description: i.GetDescription(),
		metadata:    i.GetMetadata(),
		initMode:    string(i.GetInitMode()),
		size:        i.GetSize(),
	}
}

func (i *image) Map() *repositories.Image {
	return repositories.NewImageFromDb(
		i.sha256,
		repositories.ImageType(i._type),
		i.arch,
		i.name,
		i.description,
		i.metadata,
		repositories.InitMode(i.initMode),
		i.size,
		i.MapBase(),
	)
}

type ImageRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteImageRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *ImageRepository {
	return &ImageRepository{
		dbFacade:      dbFacade,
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
		"arch",
		"name",
		"description",
		"metadata",
		"init_mode",
		"size",
	).From("images")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasIdentifier() {
		s.Where(s.Or(s.Equal("name", filter.GetIdentifier()), s.Equal("sha256", strings.ToLower(filter.GetIdentifier()))))
	}

	if filter.HasSha256() {
		s.Where(s.Equal("sha256", strings.ToLower(filter.GetSha256())))
	}

	if filter.HasType() {
		s.Where(s.Equal("type", string(filter.GetType())))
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

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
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

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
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
		"arch",
		"name",
		"description",
		"metadata",
		"init_mode",
		"size",
	)
	s.Values(
		mapped.id,
		1,
		mapped.sha256,
		mapped._type,
		mapped.arch,
		mapped.name,
		mapped.description,
		mapped.metadata,
		mapped.initMode,
		mapped.size,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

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

	s.SetMore(s.Assign("version", image.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	image.SetVersion(image.NextVersion())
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

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

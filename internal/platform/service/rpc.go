package service

import (
	"slices"

	"google.golang.org/protobuf/types/known/fieldmaskpb"

	commonv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/common/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/query"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/rpcerr"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/store"
)

// MaxBatchSize is the most ids a batch lookup may ask for.
const MaxBatchSize = 1000

// PageInfo is the protobuf PageInfo of a page.
func PageInfo(info query.PageInfo) *commonv1.PageInfo {
	return &commonv1.PageInfo{
		StartCursor:     info.StartCursor,
		EndCursor:       info.EndCursor,
		HasNextPage:     info.HasNextPage,
		HasPreviousPage: info.HasPreviousPage,
	}
}

// CheckBatchSize refuses a batch lookup of too many ids.
func CheckBatchSize(size int) error {
	if size > MaxBatchSize {
		return rpcerr.InvalidArgument("Too many ids.")
	}

	return nil
}

// MaskValues are the values of an update's mask, from the values of each field that may be updated. A mask that names
// another field, or no field, is INVALID_ARGUMENT.
func MaskValues(mask *fieldmaskpb.FieldMask, fields map[string]store.Value) ([]store.Value, error) {
	paths := slices.Clone(mask.GetPaths())
	slices.Sort(paths)
	paths = slices.Compact(paths)

	if len(paths) == 0 {
		return nil, rpcerr.InvalidArgument("The update mask names no field.")
	}

	values := make([]store.Value, 0, len(paths))

	for _, path := range paths {
		value, ok := fields[path]
		if !ok {
			return nil, rpcerr.InvalidArgument("The update mask names a field that cannot be updated: " + path + ".")
		}

		values = append(values, value)
	}

	return values, nil
}

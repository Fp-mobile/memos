package api

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	apipb "github.com/usememos/memos/proto/gen/api"
	"github.com/usememos/memos/store"
)

// ListMemoVersions returns the previous versions of a memo.
func (s *APIService) ListMemoVersions(ctx context.Context, request *apipb.ListMemoVersionsRequest) (*apipb.ListMemoVersionsResponse, error) {
	memoUID, err := ExtractMemoUIDFromName(request.GetParent())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid memo name: %v", err)
	}

	memo, err := s.Store.GetMemo(ctx, &store.FindMemo{
		UID: &memoUID,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get memo: %v", err)
	}
	if memo == nil {
		return nil, status.Errorf(codes.NotFound, "memo not found")
	}

	if err := s.checkMemoReadAccess(ctx, memo); err != nil {
		return nil, err
	}

	versions, err := s.Store.ListMemoVersions(ctx, &store.FindMemoVersion{
		MemoID: memo.ID,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list memo versions: %v", err)
	}

	response := &apipb.ListMemoVersionsResponse{
		Versions: []*apipb.MemoVersion{},
	}

	for _, version := range versions {
		creator, err := s.Store.GetUser(ctx, &store.FindUser{
			ID: &version.CreatorID,
		})
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get version creator: %v", err)
		}
		if creator == nil {
			return nil, status.Errorf(codes.Internal, "memo version creator not found")
		}

		response.Versions = append(response.Versions, &apipb.MemoVersion{
			Id:         version.ID,
			Creator:    BuildUserName(creator.Username),
			Content:    version.Content,
			CreateTime: timestamppb.New(time.Unix(version.CreatedTs, 0)),
		})
	}

	return response, nil
}

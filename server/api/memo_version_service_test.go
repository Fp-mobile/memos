package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	apipb "github.com/usememos/memos/proto/gen/api"
	"github.com/usememos/memos/store"
)

func TestListMemoVersions(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t)

	owner, err := svc.Store.CreateUser(ctx, &store.User{
		Username: "version-owner",
		Role:     store.RoleUser,
		Email:    "version-owner@example.com",
	})
	require.NoError(t, err)

	ownerCtx := userCtx(ctx, owner.ID)

	memo, err := svc.CreateMemo(ownerCtx, &apipb.CreateMemoRequest{
		Memo: &apipb.Memo{
			Content:    "original content",
			Visibility: apipb.Visibility_PRIVATE,
		},
	})
	require.NoError(t, err)

	_, err = svc.UpdateMemo(ownerCtx, &apipb.UpdateMemoRequest{
		Memo: &apipb.Memo{
			Name:    memo.Name,
			Content: "updated content",
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"content"},
		},
	})
	require.NoError(t, err)

	response, err := svc.ListMemoVersions(ownerCtx, &apipb.ListMemoVersionsRequest{
		Parent: memo.Name,
	})
	require.NoError(t, err)

	require.Len(t, response.Versions, 1)

	version := response.Versions[0]
	require.Positive(t, version.Id)
	require.Equal(t, "original content", version.Content)
	require.Equal(t, BuildUserName(owner.Username), version.Creator)
	require.NotNil(t, version.CreateTime)
	require.True(t, version.CreateTime.IsValid())

	currentMemo, err := svc.GetMemo(ownerCtx, &apipb.GetMemoRequest{
		Name: memo.Name,
	})
	require.NoError(t, err)
	require.Equal(t, "updated content", currentMemo.Content)
}

func TestListMemoVersionsRequiresReadAccess(t *testing.T) {
	ctx := context.Background()
	svc := newIntegrationService(t)

	owner, err := svc.Store.CreateUser(ctx, &store.User{
		Username: "version-private-owner",
		Role:     store.RoleUser,
		Email:    "version-private-owner@example.com",
	})
	require.NoError(t, err)

	outsider, err := svc.Store.CreateUser(ctx, &store.User{
		Username: "version-outsider",
		Role:     store.RoleUser,
		Email:    "version-outsider@example.com",
	})
	require.NoError(t, err)

	ownerCtx := userCtx(ctx, owner.ID)
	outsiderCtx := userCtx(ctx, outsider.ID)

	memo, err := svc.CreateMemo(ownerCtx, &apipb.CreateMemoRequest{
		Memo: &apipb.Memo{
			Content:    "private original content",
			Visibility: apipb.Visibility_PRIVATE,
		},
	})
	require.NoError(t, err)

	_, err = svc.UpdateMemo(ownerCtx, &apipb.UpdateMemoRequest{
		Memo: &apipb.Memo{
			Name:    memo.Name,
			Content: "private updated content",
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"content"},
		},
	})
	require.NoError(t, err)

	_, err = svc.ListMemoVersions(outsiderCtx, &apipb.ListMemoVersionsRequest{
		Parent: memo.Name,
	})

	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

package api

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/usememos/memos/core/memoreminder"
	"github.com/usememos/memos/internal/ratelimit"
	apipb "github.com/usememos/memos/proto/gen/api"
	"github.com/usememos/memos/store"
)

// GetMemoReminder returns a memo's reminder. Only the memo's creator may call this.
func (s *APIService) GetMemoReminder(ctx context.Context, request *apipb.GetMemoReminderRequest) (*apipb.MemoReminder, error) {
	memoUID, err := ExtractMemoUIDFromReminderName(request.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid reminder name: %v", err)
	}
	_, memo, err := s.getReminderMemo(ctx, memoUID)
	if err != nil {
		return nil, err
	}
	reminder, err := s.getMemoReminderByMemo(ctx, memo)
	if err != nil {
		return nil, err
	}
	return convertMemoReminderFromStore(reminder, memo.UID, time.Now()), nil
}

// ListMemoReminders lists the caller's reminders across all of their memos.
func (s *APIService) ListMemoReminders(ctx context.Context, _ *apipb.ListMemoRemindersRequest) (*apipb.ListMemoRemindersResponse, error) {
	user, err := s.requireReminderUser(ctx)
	if err != nil {
		return nil, err
	}
	reminders, err := s.Store.ListMemoReminders(ctx, &store.FindMemoReminder{CreatorID: &user.ID})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list memo reminders")
	}
	response := &apipb.ListMemoRemindersResponse{}
	if len(reminders) == 0 {
		return response, nil
	}

	memoIDs := make([]int32, len(reminders))
	for i, reminder := range reminders {
		memoIDs[i] = reminder.MemoID
	}
	memos, err := s.Store.ListMemos(ctx, &store.FindMemo{IDList: memoIDs, ExcludeContent: true})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list reminder memos")
	}
	memoUIDs := make(map[int32]string, len(memos))
	for _, memo := range memos {
		// A reminder stays visible only while its memo still belongs to the caller.
		if memoreminder.CanManage(user, memo) {
			memoUIDs[memo.ID] = memo.UID
		}
	}

	now := time.Now()
	for _, reminder := range reminders {
		if memoUID, ok := memoUIDs[reminder.MemoID]; ok {
			response.Reminders = append(response.Reminders, convertMemoReminderFromStore(reminder, memoUID, now))
		}
	}
	return response, nil
}

// UpsertMemoReminder creates a memo's reminder, or replaces it if one exists.
// Only the memo's creator may call this.
func (s *APIService) UpsertMemoReminder(ctx context.Context, request *apipb.UpsertMemoReminderRequest) (*apipb.MemoReminder, error) {
	if request.Reminder == nil {
		return nil, status.Errorf(codes.InvalidArgument, "reminder is required")
	}
	memoUID, err := ExtractMemoUIDFromReminderName(request.Reminder.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid reminder name: %v", err)
	}
	user, memo, err := s.getReminderMemo(ctx, memoUID)
	if err != nil {
		return nil, err
	}
	if err := s.throttleAndCharge(ratelimit.ScopeWriteUser, userKey(user.ID), 1); err != nil {
		return nil, err
	}
	if err := s.requireAssignedMemoWritable(ctx, memo, user); err != nil {
		return nil, err
	}

	reminder, err := convertMemoReminderToStore(request.Reminder)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid reminder: %v", err)
	}
	reminder.MemoID = memo.ID
	reminder.CreatorID = user.ID
	if err := memoreminder.Normalize(reminder); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid reminder: %v", err)
	}
	saved, err := s.Store.UpsertMemoReminder(ctx, reminder)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save memo reminder")
	}
	return convertMemoReminderFromStore(saved, memo.UID, time.Now()), nil
}

// DeleteMemoReminder removes a memo's reminder and its completed occurrences.
// Only the memo's creator may call this.
func (s *APIService) DeleteMemoReminder(ctx context.Context, request *apipb.DeleteMemoReminderRequest) (*emptypb.Empty, error) {
	memoUID, err := ExtractMemoUIDFromReminderName(request.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid reminder name: %v", err)
	}
	user, memo, err := s.getReminderMemo(ctx, memoUID)
	if err != nil {
		return nil, err
	}
	if err := s.throttleAndCharge(ratelimit.ScopeWriteUser, userKey(user.ID), 1); err != nil {
		return nil, err
	}
	if _, err := s.getMemoReminderByMemo(ctx, memo); err != nil {
		return nil, err
	}
	if err := s.Store.DeleteMemoReminder(ctx, &store.DeleteMemoReminder{MemoID: &memo.ID}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to delete memo reminder")
	}
	return &emptypb.Empty{}, nil
}

// ListMemoReminderOccurrences lists the completed occurrences of a reminder.
// Only the memo's creator may call this.
func (s *APIService) ListMemoReminderOccurrences(ctx context.Context, request *apipb.ListMemoReminderOccurrencesRequest) (*apipb.ListMemoReminderOccurrencesResponse, error) {
	memoUID, err := ExtractMemoUIDFromName(request.Parent)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid memo name: %v", err)
	}
	find := &store.FindMemoReminderOccurrence{}
	if request.StartDate != "" {
		if _, err := memoreminder.ParseDate(request.StartDate); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid start_date: %v", err)
		}
		find.FromDate = &request.StartDate
	}
	if request.EndDate != "" {
		if _, err := memoreminder.ParseDate(request.EndDate); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid end_date: %v", err)
		}
		find.ToDate = &request.EndDate
	}

	_, memo, err := s.getReminderMemo(ctx, memoUID)
	if err != nil {
		return nil, err
	}
	reminder, err := s.getMemoReminderByMemo(ctx, memo)
	if err != nil {
		return nil, err
	}
	find.ReminderID = &reminder.ID
	occurrences, err := s.Store.ListMemoReminderOccurrences(ctx, find)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list reminder occurrences")
	}
	response := &apipb.ListMemoReminderOccurrencesResponse{}
	for _, occurrence := range occurrences {
		response.Occurrences = append(response.Occurrences, convertMemoReminderOccurrenceFromStore(occurrence, memo.UID))
	}
	return response, nil
}

// CreateMemoReminderOccurrence marks one occurrence of a reminder done.
// Only the memo's creator may call this.
func (s *APIService) CreateMemoReminderOccurrence(ctx context.Context, request *apipb.CreateMemoReminderOccurrenceRequest) (*apipb.MemoReminderOccurrence, error) {
	if request.Occurrence == nil {
		return nil, status.Errorf(codes.InvalidArgument, "occurrence is required")
	}
	memoUID, err := ExtractMemoUIDFromName(request.Parent)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid memo name: %v", err)
	}
	date, err := memoreminder.ParseDate(request.Occurrence.OccurrenceDate)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid occurrence_date: %v", err)
	}
	user, memo, err := s.getReminderMemo(ctx, memoUID)
	if err != nil {
		return nil, err
	}
	if err := s.throttleAndCharge(ratelimit.ScopeWriteUser, userKey(user.ID), 1); err != nil {
		return nil, err
	}
	if err := s.requireAssignedMemoWritable(ctx, memo, user); err != nil {
		return nil, err
	}
	reminder, err := s.getMemoReminderByMemo(ctx, memo)
	if err != nil {
		return nil, err
	}
	schedule, err := memoreminder.NewSchedule(reminder)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to read reminder schedule")
	}
	if err := schedule.CheckCompletable(date, time.Now()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	occurrence, err := s.Store.CreateMemoReminderOccurrence(ctx, &store.MemoReminderOccurrence{
		ReminderID:     reminder.ID,
		OccurrenceDate: request.Occurrence.OccurrenceDate,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to mark reminder occurrence done")
	}
	return convertMemoReminderOccurrenceFromStore(occurrence, memo.UID), nil
}

// DeleteMemoReminderOccurrence unmarks a completed occurrence.
// Only the memo's creator may call this.
func (s *APIService) DeleteMemoReminderOccurrence(ctx context.Context, request *apipb.DeleteMemoReminderOccurrenceRequest) (*emptypb.Empty, error) {
	memoUID, date, err := ExtractMemoReminderOccurrenceFromName(request.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid occurrence name: %v", err)
	}
	if _, err := memoreminder.ParseDate(date); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid occurrence name: %v", err)
	}
	user, memo, err := s.getReminderMemo(ctx, memoUID)
	if err != nil {
		return nil, err
	}
	if err := s.throttleAndCharge(ratelimit.ScopeWriteUser, userKey(user.ID), 1); err != nil {
		return nil, err
	}
	reminder, err := s.getMemoReminderByMemo(ctx, memo)
	if err != nil {
		return nil, err
	}
	if err := s.Store.DeleteMemoReminderOccurrence(ctx, &store.DeleteMemoReminderOccurrence{
		ReminderID:     reminder.ID,
		OccurrenceDate: date,
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to unmark reminder occurrence")
	}
	return &emptypb.Empty{}, nil
}

// requireReminderUser returns the signed-in user.
func (s *APIService) requireReminderUser(ctx context.Context) (*store.User, error) {
	user, err := s.fetchCurrentUser(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user")
	}
	if user == nil {
		return nil, status.Errorf(codes.Unauthenticated, "user not authenticated")
	}
	return user, nil
}

// getReminderMemo returns the signed-in user and the memo, once the user is
// allowed to manage the memo's reminder.
func (s *APIService) getReminderMemo(ctx context.Context, memoUID string) (*store.User, *store.Memo, error) {
	user, err := s.requireReminderUser(ctx)
	if err != nil {
		return nil, nil, err
	}
	memo, err := s.Store.GetMemo(ctx, &store.FindMemo{UID: &memoUID})
	if err != nil {
		return nil, nil, status.Errorf(codes.Internal, "failed to get memo")
	}
	if memo == nil {
		return nil, nil, status.Errorf(codes.NotFound, "memo not found")
	}
	if !memoreminder.CanManage(user, memo) {
		return nil, nil, status.Errorf(codes.PermissionDenied, "permission denied")
	}
	return user, memo, nil
}

// getMemoReminderByMemo returns the memo's reminder, or NOT_FOUND.
func (s *APIService) getMemoReminderByMemo(ctx context.Context, memo *store.Memo) (*store.MemoReminder, error) {
	reminder, err := s.Store.GetMemoReminder(ctx, &store.FindMemoReminder{MemoID: &memo.ID})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get memo reminder")
	}
	if reminder == nil {
		return nil, status.Errorf(codes.NotFound, "memo reminder not found")
	}
	return reminder, nil
}

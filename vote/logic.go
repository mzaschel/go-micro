package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrInvalidOptions = errors.New("invalid option ids")
	ErrPollNotFound   = errors.New("poll not found")
	ErrPollClosed     = errors.New("poll is closed")
	ErrUpstream       = errors.New("poll service unavailable")
)

type VoteStore interface {
	Create(ctx context.Context, vote VoteModel) (VoteModel, error)
	FindByUUID(ctx context.Context, voteUUID string) (VoteModel, error)
	FindByVoteKey(ctx context.Context, voteKey string) ([]VoteModel, error)
	UpdateOptionsByUUID(ctx context.Context, voteUUID string, optionIDs []int) error
	DeleteByUUID(ctx context.Context, voteUUID string) error
}

type PollFetcher interface {
	GetPollInternal(ctx context.Context, voteKey string) (PollModel, error)
}

type Logic struct {
	repo       VoteStore
	pollClient PollFetcher
}

func NewLogic(repo VoteStore, pollClient PollFetcher) *Logic {
	return &Logic{
		repo:       repo,
		pollClient: pollClient,
	}
}

func (l *Logic) NewVote(ctx context.Context, req CreateVoteRequest) (VoteModel, error) {
	if req.VoteKey == "" {
		return VoteModel{}, fmt.Errorf("%w: vote_key is required", ErrInvalidInput)
	}

	poll, err := l.pollClient.GetPollInternal(ctx, req.VoteKey)
	if err != nil {
		return VoteModel{}, err
	}
	if !isPollOpen(poll) {
		return VoteModel{}, ErrPollClosed
	}
	if err := validateOptionIDs(poll, req.OptionIDs); err != nil {
		return VoteModel{}, err
	}

	vote := VoteModel{
		VoteUUID:  uuid.NewString(),
		VoteKey:   req.VoteKey,
		OptionIDs: req.OptionIDs,
	}

	created, err := l.repo.Create(ctx, vote)
	if err != nil {
		return VoteModel{}, fmt.Errorf("creating vote: %w", err)
	}
	return created, nil
}

func (l *Logic) ChangeVote(ctx context.Context, voteUUID string, req UpdateVoteRequest) (VoteModel, error) {
	if voteUUID == "" {
		return VoteModel{}, fmt.Errorf("%w: vote_uuid is required", ErrInvalidInput)
	}

	existing, err := l.repo.FindByUUID(ctx, voteUUID)
	if err != nil {
		return VoteModel{}, err
	}

	poll, err := l.pollClient.GetPollInternal(ctx, existing.VoteKey)
	if err != nil {
		return VoteModel{}, err
	}
	if !isPollOpen(poll) {
		return VoteModel{}, ErrPollClosed
	}
	if err := validateOptionIDs(poll, req.OptionIDs); err != nil {
		return VoteModel{}, err
	}

	if err := l.repo.UpdateOptionsByUUID(ctx, voteUUID, req.OptionIDs); err != nil {
		return VoteModel{}, fmt.Errorf("updating vote: %w", err)
	}

	existing.OptionIDs = req.OptionIDs
	return existing, nil
}

func (l *Logic) ShowVote(ctx context.Context, voteUUID string) (VoteModel, error) {
	if voteUUID == "" {
		return VoteModel{}, fmt.Errorf("%w: vote_uuid is required", ErrInvalidInput)
	}
	return l.repo.FindByUUID(ctx, voteUUID)
}

func (l *Logic) RemoveVote(ctx context.Context, voteUUID string) error {
	if voteUUID == "" {
		return fmt.Errorf("%w: vote_uuid is required", ErrInvalidInput)
	}

	existing, err := l.repo.FindByUUID(ctx, voteUUID)
	if err != nil {
		return err
	}

	poll, err := l.pollClient.GetPollInternal(ctx, existing.VoteKey)
	if err != nil {
		return err
	}
	if !isPollOpen(poll) {
		return ErrPollClosed
	}

	return l.repo.DeleteByUUID(ctx, voteUUID)
}

func (l *Logic) GetAllVoteOptions(ctx context.Context, voteKey string) ([][]int, error) {
	if voteKey == "" {
		return nil, fmt.Errorf("%w: vote_key is required", ErrInvalidInput)
	}

	votes, err := l.repo.FindByVoteKey(ctx, voteKey)
	if err != nil {
		return nil, err
	}

	result := make([][]int, 0, len(votes))
	for _, v := range votes {
		if v.OptionIDs == nil {
			result = append(result, []int{})
		} else {
			result = append(result, v.OptionIDs)
		}
	}
	return result, nil
}

func isPollOpen(poll PollModel) bool {
	if poll.OpenUntil != nil && poll.OpenUntil.Before(time.Now()) {
		return false
	}
	return true
}

func validateOptionIDs(poll PollModel, optionIDs []int) error {
	if len(optionIDs) == 0 {
		return fmt.Errorf("%w: at least one option must be selected", ErrInvalidOptions)
	}
	if len(optionIDs) > 1 && !poll.AllowMultiple {
		return fmt.Errorf("%w: multiple options are not allowed for this poll", ErrInvalidOptions)
	}

	valid := make(map[int]struct{}, len(poll.Options))
	for _, opt := range poll.Options {
		valid[opt.ID] = struct{}{}
	}

	seen := make(map[int]struct{}, len(optionIDs))
	for _, id := range optionIDs {
		if _, ok := valid[id]; !ok {
			return fmt.Errorf("%w: option %d does not exist", ErrInvalidOptions, id)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("%w: duplicate option %d", ErrInvalidOptions, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

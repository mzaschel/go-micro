package main

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
)

type Logic struct {
	repo       Repository[VoteModel]
	pollClient PollClient
}

func (l Logic) newVote(model VoteModel) (VoteModel, error) {
	var null VoteModel
	if model.VoteKey == "" || !l.isVoteAllowed(model) {
		return null, fmt.Errorf("Vote is not allowed")
	}
	newUuid := uuid.NewString()
	model.VoteUuid = &newUuid
	model.Id = nil
	if ret, err := l.repo.Create(context.Background(), model); err != nil {
		return null, fmt.Errorf("Error inserting to database")
	} else {
		return ret, nil
	}
}

func (l Logic) changeVote(model VoteModel, voteUuid string) (VoteModel, error) {
	var null VoteModel
	if voteUuid == "" || !l.isVoteAllowed(model) {
		return null, fmt.Errorf("Vote is not allowed")
	}
	dbVm, err := l.getVoteModelFromUuid(voteUuid)
	if err != nil {
		return null, fmt.Errorf("Error fetching existing data")
	}

	model.Id = dbVm.Id
	model.VoteKey = dbVm.VoteKey
	model.VoteUuid = &voteUuid

	err = l.repo.Update(context.Background(), model.Id.Hex(), model)
	if err != nil {
		return null, fmt.Errorf("updating database failed")
	}

	return model, nil
}

func (l Logic) showVote(voteUuid string) (VoteModel, error) {
	var null VoteModel
	if voteUuid == "" {
		return null, fmt.Errorf("No uuid given")
	}
	ret, err := l.getVoteModelFromUuid(voteUuid)
	if err != nil {
		return null, fmt.Errorf("No vote found")
	}
	return ret, nil
}

func (l Logic) removeVote(voteUuid string) error {
	if voteUuid == "" || !l.isVoteDeletionAllowed(voteUuid) {
		return fmt.Errorf("Poll may be closed, deletion unsuccessful")
	}
	if err := l.repo.Delete(context.Background(), voteUuid); err != nil {
		return fmt.Errorf("Deletion failed")
	}
	return nil
}

func (l Logic) getAllVotes(voteKey string) ([]VoteModel, error) {
	var null []VoteModel
	if voteKey == "" {
		return null, fmt.Errorf("No voteKey submitted")
	}
	ret, err := l.repo.FindAll(context.Background(), bson.M{"vote_key": voteKey})
	if err != nil || len(ret) < 1 {
		return null, fmt.Errorf("No datasets found")
	}
	return ret, nil
}

func (l Logic) isVoteAllowed(model VoteModel) bool {
	var voteKey string
	if model.VoteKey == "" && model.VoteUuid != nil && *model.VoteUuid != "" {
		voteModel, err := l.getVoteModelFromUuid(*model.VoteUuid)
		if err != nil {
			return false
		}
		voteKey = voteModel.VoteKey
	} else if model.VoteKey != "" {
		voteKey = model.VoteKey
	} else {
		return false
	}

	pm := l.getPollModel(voteKey)
	if pm == nil || !l.isPollOpen(*pm) {
		return false
	}

	if len(model.OptionIds) < 1 {
		return false
	} else if len(model.OptionIds) > 1 && !pm.AllowMultiple {
		return false
	}
	return true
}

func (l Logic) isVoteDeletionAllowed(voteUuid string) bool {
	if voteUuid == "" {
		return false
	}
	voteModel, err := l.getVoteModelFromUuid(voteUuid)
	if err != nil {
		return false
	}
	pollModel := l.getPollModel(voteModel.VoteKey)
	if pollModel == nil || !l.isPollOpen(*pollModel) {
		return false
	}
	return true
}

func (l Logic) isPollOpen(pollModel PollModel) bool {
	if pollModel.OpenUntil != nil && pollModel.OpenUntil.Before(time.Now()) {
		return false
	}
	return true
}

func (l Logic) getPollModel(voteKey string) *PollModel {
	if pm, err := l.pollClient.getPollInternal(voteKey); err != nil {
		return nil
	} else {
		return &pm
	}
}

func (l Logic) getVoteModelFromUuid(voteUuid string) (VoteModel, error) {
	var null [1]VoteModel
	if voteUuid == "" {
		return null[0], fmt.Errorf("No uuid given")
	}

	ret, err := l.repo.FindAll(context.Background(), bson.M{"vote_uuid": voteUuid})
	if err != nil || len(null) < 1 {
		return null[0], fmt.Errorf("Error reading from database")
	}
	return ret[0], nil
}

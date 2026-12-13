package http

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

func toSaveProblemCommand(request *SaveProblemRequest) (ports.SaveProblemCommand, error) {
	problemID, err := uuid.Parse(request.ID)
	if err != nil {
		return ports.SaveProblemCommand{}, fmt.Errorf("parse problem id: %w", err)
	}
	difficultyID, err := uuid.Parse(request.DifficultyID)
	if err != nil {
		return ports.SaveProblemCommand{}, fmt.Errorf("parse difficulty id: %w", err)
	}
	tagIDs, err := parseProblemTagIDs(request.TagIDs)
	if err != nil {
		return ports.SaveProblemCommand{}, err
	}
	groups := make([]ports.ProblemSaveTestcaseGroup, len(request.Groups))
	for groupIndex, group := range request.Groups {
		groups[groupIndex].StopOnFailure = group.StopOnFailure
		groups[groupIndex].Cases = make([]ports.ProblemSaveTestcase, len(group.Cases))
		for caseIndex, testcase := range group.Cases {
			var testCaseID *uuid.UUID
			if testcase.TestCaseID != nil {
				id, err := uuid.Parse(*testcase.TestCaseID)
				if err != nil {
					return ports.SaveProblemCommand{}, fmt.Errorf("parse testcase id at group %d case %d: %w", groupIndex, caseIndex, err)
				}
				testCaseID = &id
			}
			groups[groupIndex].Cases[caseIndex] = ports.ProblemSaveTestcase{TestCaseID: testCaseID, Kind: testcase.Kind, Input: []byte(testcase.Input), ExpectedOutput: []byte(testcase.ExpectedOutput)}
		}
	}
	return ports.SaveProblemCommand{
		ProblemID: problemID, ExpectedVersion: request.ExpectedVersion, CatalogVersion: request.CatalogVersion,
		Title: request.Title, StatementMarkdown: []byte(request.StatementMarkdown),
		Reward:     ports.RewardIntent{DifficultyID: difficultyID, TagIDs: tagIDs},
		Limits:     entity.Limits{CPUTimeMilliseconds: request.CPUTimeLimitMs, WallTimeMilliseconds: request.WallTimeLimitMs, MemoryKilobytes: request.MemoryLimitKb, OutputBytes: request.OutputLimitBytes, ProcessCount: request.ProcessLimit},
		CheckerKey: request.CheckerKey, CheckerVersion: request.CheckerVersion, CheckerConfig: append([]byte(nil), request.CheckerConfig...), AllowedRuntimeKeys: append([]string(nil), request.AllowedRuntimeKeys...), Groups: groups, Reason: request.Reason,
	}, nil
}

func toArchiveCommand(request *ArchiveProblemRequest) (ports.ArchiveCommand, error) {
	problemID, err := uuid.Parse(request.ID)
	if err != nil {
		return ports.ArchiveCommand{}, fmt.Errorf("parse problem id: %w", err)
	}
	return ports.ArchiveCommand{ProblemID: problemID, ExpectedVersion: request.ExpectedVersion, Reason: request.Reason}, nil
}

func toRestoreCommand(request *RestoreProblemRequest) (ports.RestoreCommand, error) {
	problemID, err := uuid.Parse(request.ID)
	if err != nil {
		return ports.RestoreCommand{}, fmt.Errorf("parse problem id: %w", err)
	}
	return ports.RestoreCommand{
		ProblemID:       problemID,
		ExpectedVersion: request.ExpectedVersion,
		Reason:          request.Reason,
	}, nil
}

func toRollbackCommand(request *RollbackProblemRequest) (ports.RollbackCommand, error) {
	problemID, err := uuid.Parse(request.ID)
	if err != nil {
		return ports.RollbackCommand{}, fmt.Errorf("parse problem id: %w", err)
	}
	problemVersionID, err := uuid.Parse(request.ProblemVersionID)
	if err != nil {
		return ports.RollbackCommand{}, fmt.Errorf("parse problem version id: %w", err)
	}
	return ports.RollbackCommand{
		ProblemID:        problemID,
		ProblemVersionID: problemVersionID,
		ExpectedVersion:  request.ExpectedVersion,
		Reason:           request.Reason,
	}, nil
}

package db

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ports"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
)

func (spec *rerunExecution) pinLatestProblemVersion(
	ctx context.Context,
	client *generate.Client,
) error {
	rows, err := client.Problem.QueryContext(ctx, `
		SELECT version.snapshot
		FROM problems AS problem
		JOIN problem_versions AS version
			ON version.problem_id = problem.id AND version.version = problem.version
		WHERE problem.id = $1
		FOR SHARE OF problem`, spec.problemID)
	if err != nil {
		return fmt.Errorf("read latest problem version for rejudge: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read latest problem version for rejudge: %w", err)
		}
		return ports.ErrOperationConflict
	}
	var encoded []byte
	if err := rows.Scan(&encoded); err != nil {
		return fmt.Errorf("scan latest problem version for rejudge: %w", err)
	}
	if rows.Next() || rows.Err() != nil {
		return ports.ErrOperationConflict
	}
	var version problementity.ProblemVersion
	if err := json.Unmarshal(encoded, &version); err != nil {
		return fmt.Errorf("decode latest problem version for rejudge: %w", err)
	}
	version.Reward.Checksum = version.RewardChecksum
	if version.Validate() != nil || version.ProblemID != spec.problemID {
		return ports.ErrOperationConflict
	}
	if !containsRuntimeKey(version.AllowedRuntimeKeys, spec.runtimeKey) {
		return ports.ErrOperationConflict
	}
	reward, err := json.Marshal(version.Reward)
	if err != nil {
		return fmt.Errorf("encode latest problem reward snapshot: %w", err)
	}
	spec.problemVersionID = version.ID
	spec.testsetRevisionID = version.TestsetRevisionID
	spec.testPackageSHA256 = append([]byte(nil), version.TestPackageChecksum[:]...)
	spec.testCount = version.TestCount
	spec.checkerKey = version.CheckerKey
	spec.checkerVersion = version.CheckerVersion
	spec.checkerConfig = append(json.RawMessage(nil), version.CheckerConfig...)
	spec.rewardSnapshot = reward
	spec.rewardSnapshotChecksum = append([]byte(nil), version.RewardChecksum[:]...)
	spec.cpuTimeLimitMS = version.Limits.CPUTimeMilliseconds
	spec.wallTimeLimitMS = version.Limits.WallTimeMilliseconds
	spec.memoryLimitKB = version.Limits.MemoryKilobytes
	spec.outputLimitBytes = version.Limits.OutputBytes
	spec.processLimit = version.Limits.ProcessCount
	return nil
}

func containsRuntimeKey(values []string, key string) bool {
	for _, value := range values {
		if value == key {
			return true
		}
	}
	return false
}

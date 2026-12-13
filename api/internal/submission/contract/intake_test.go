package contract

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestRunExecutionChecksumIsDeterministicAcrossJSONFormatting(t *testing.T) {
	input := validRunExecutionChecksumInputForTest()
	first, err := ComputeRunExecutionChecksum(input)
	if err != nil {
		t.Fatalf("ComputeRunExecutionChecksum() error = %v", err)
	}
	input.ArtifactManifest = json.RawMessage(
		`[ { "executable": true, "path": "main" } ]`,
	)
	input.CheckerConfig = json.RawMessage(`{ "epsilon": 0.001 }`)
	input.RewardSnapshot = json.RawMessage(`{ "base_exp": 100 }`)
	second, err := ComputeRunExecutionChecksum(input)
	if err != nil {
		t.Fatalf("ComputeRunExecutionChecksum() reformatted error = %v", err)
	}
	if first != second {
		t.Fatalf("canonical checksum changed: %x != %x", first, second)
	}
}

func TestRunExecutionChecksumBindsEveryExecutionIdentity(t *testing.T) {
	original := validRunExecutionChecksumInputForTest()
	want, err := ComputeRunExecutionChecksum(original)
	if err != nil {
		t.Fatalf("ComputeRunExecutionChecksum() error = %v", err)
	}
	mutations := []struct {
		name   string
		mutate func(*RunExecutionChecksumInput)
	}{
		{"runtime", func(value *RunExecutionChecksumInput) { value.RuntimeKey = "go.next" }},
		{"profile", func(value *RunExecutionChecksumInput) { value.RuntimeProfileVersion = "2026.07.2" }},
		{"image", func(value *RunExecutionChecksumInput) {
			value.SandboxImageDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		}},
		{"checker", func(value *RunExecutionChecksumInput) { value.CheckerVersion = "v2" }},
		{"release approval", func(value *RunExecutionChecksumInput) {
			value.ApprovedReleaseManifestChecksum = "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
		}},
		{"checker implementation", func(value *RunExecutionChecksumInput) {
			value.CheckerImplementationChecksum = "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
		}},
		{"limits", func(value *RunExecutionChecksumInput) { value.WallTimeMilliseconds++ }},
		{"source", func(value *RunExecutionChecksumInput) { value.SourceSHA256[1]++ }},
		{"problem revision", func(value *RunExecutionChecksumInput) { value.ProblemVersionID = uuid.New() }},
		{"manifest", func(value *RunExecutionChecksumInput) {
			value.ArtifactManifest = json.RawMessage(`[{"path":"other","executable":true}]`)
		}},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := original
			mutation.mutate(&changed)
			got, err := ComputeRunExecutionChecksum(changed)
			if err != nil {
				t.Fatalf("ComputeRunExecutionChecksum() error = %v", err)
			}
			if got == want {
				t.Fatal("execution identity mutation did not change checksum")
			}
		})
	}
}

func TestRunExecutionChecksumRejectsMalformedOrTrailingJSON(t *testing.T) {
	for _, value := range []json.RawMessage{
		json.RawMessage(``),
		json.RawMessage(`[]`),
		json.RawMessage(`[{"path":"main"}] trailing`),
		json.RawMessage(`{"path":"main"}`),
	} {
		input := validRunExecutionChecksumInputForTest()
		input.ArtifactManifest = value
		if _, err := ComputeRunExecutionChecksum(input); err == nil {
			t.Fatalf("artifact manifest %q unexpectedly accepted", value)
		}
	}
}

func TestRunExecutionChecksumRejectsMalformedIdentifiersAndDigests(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*RunExecutionChecksumInput)
	}{
		{name: "runtime identifier", mutate: func(value *RunExecutionChecksumInput) {
			value.RuntimeKey = "Go latest"
		}},
		{name: "release identifier", mutate: func(value *RunExecutionChecksumInput) {
			value.ReleaseID = " release"
		}},
		{name: "image digest", mutate: func(value *RunExecutionChecksumInput) {
			value.SandboxImageDigest = "sha256:1234"
		}},
		{name: "approval digest", mutate: func(value *RunExecutionChecksumInput) {
			value.ApprovedReleaseManifestChecksum = "sha256:xyz"
		}},
		{name: "checker implementation digest", mutate: func(value *RunExecutionChecksumInput) {
			value.CheckerImplementationChecksum = "sha256:1234"
		}},
		{name: "profile digest", mutate: func(value *RunExecutionChecksumInput) {
			value.CapabilityProfileHash = "sha256:1234"
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validRunExecutionChecksumInputForTest()
			test.mutate(&input)
			if _, err := ComputeRunExecutionChecksum(input); err == nil {
				t.Fatal("malformed immutable execution identity was accepted")
			}
		})
	}
}

func validRunExecutionChecksumInputForTest() RunExecutionChecksumInput {
	return RunExecutionChecksumInput{
		SubmissionID:                    uuid.New(),
		UserID:                          uuid.New(),
		ProblemID:                       uuid.New(),
		RunNumber:                       1,
		ProblemVersionID:                uuid.New(),
		TestsetRevisionID:               uuid.New(),
		TestPackageSHA256:               [32]byte{3},
		TestCount:                       2,
		Language:                        "go",
		RuntimeKey:                      "go",
		RuntimeProfileVersion:           "2026.07.1",
		CompilerVersion:                 "go1.25.10",
		RuntimeBootstrapVersion:         "go-module-workspace.v1",
		SandboxImageDigest:              "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		CompileCommandID:                "go.compile.v1",
		RunCommandID:                    "go.run.v1",
		ArtifactManifestVersion:         "go-artifact.v1",
		ArtifactManifestChecksum:        "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		ArtifactManifest:                json.RawMessage(`[{"path":"main","executable":true}]`),
		SupervisorProtocol:              "supervisor.v1",
		CheckerKey:                      "exact",
		CheckerVersion:                  "v1",
		CheckerConfig:                   json.RawMessage(`{"epsilon":0.001}`),
		ReleaseID:                       "judge-release.2026.07.28.1",
		ApprovedReleaseManifestChecksum: "sha256:3333333333333333333333333333333333333333333333333333333333333333",
		CheckerImplementationChecksum:   "sha256:4444444444444444444444444444444444444444444444444444444444444444",
		CapabilityProfileHash:           "sha256:5555555555555555555555555555555555555555555555555555555555555555",
		RewardSnapshot:                  json.RawMessage(`{"base_exp":100}`),
		RewardSnapshotChecksum:          [32]byte{1},
		CPUTimeMilliseconds:             1000,
		WallTimeMilliseconds:            2000,
		MemoryKilobytes:                 262144,
		OutputBytes:                     1 << 20,
		ProcessCount:                    16,
		CompileCPUMilliseconds:          5000,
		CompileWallMilliseconds:         10000,
		TotalWallMilliseconds:           30000,
		SourceSHA256:                    [32]byte{2},
		RunExecutionProtocol:            "run-execution.v1",
	}
}

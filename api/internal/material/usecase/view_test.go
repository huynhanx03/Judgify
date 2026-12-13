package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/security/authentication"
	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/ports"
)

type viewRepositoryStub struct {
	authenticated bool
	counted       bool
	err           error
	calls         int
}

func (stub *viewRepositoryStub) RecordView(
	_ context.Context,
	_ uuid.UUID,
	authenticated bool,
) (bool, error) {
	stub.calls++
	stub.authenticated = authenticated
	return stub.counted, stub.err
}

func TestRecordViewUsesVisibilityAndReturnsAggregateOutcome(t *testing.T) {
	materialID := uuid.New()
	now := time.Now().UTC()
	principal := authentication.Principal{
		Authenticated:      true,
		UserID:             uuid.NewString(),
		SessionID:          uuid.NewString(),
		TokenID:            uuid.NewString(),
		AuthenticatedAt:    now.Add(-time.Minute),
		AuthenticatedUntil: now.Add(time.Hour),
	}

	tests := []struct {
		name        string
		ctx         context.Context
		counted     bool
		wantAuth    bool
		wantCounted bool
		wantErr     error
	}{
		{
			name:        "anonymous visible material increments stats",
			ctx:         context.Background(),
			counted:     true,
			wantCounted: true,
		},
		{
			name:        "authenticated visibility is passed to repository",
			ctx:         authentication.WithPrincipal(context.Background(), principal),
			counted:     true,
			wantAuth:    true,
			wantCounted: true,
		},
		{
			name: "invisible material is not counted",
			ctx:  context.Background(),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &viewRepositoryStub{counted: test.counted}
			service, err := NewViewService(ViewDependencies{Repository: repository})
			require.NoError(t, err)

			counted, err := service.Record(test.ctx, materialID)

			require.NoError(t, err)
			require.Equal(t, test.wantCounted, counted)
			require.Equal(t, test.wantAuth, repository.authenticated)
			require.Equal(t, 1, repository.calls)
		})
	}
}

func TestRecordViewRejectsInvalidMaterialAndPropagatesRepositoryFailure(t *testing.T) {
	repository := &viewRepositoryStub{err: errors.New("database unavailable")}
	service, err := NewViewService(ViewDependencies{Repository: repository})
	require.NoError(t, err)

	counted, err := service.Record(context.Background(), uuid.Nil)
	require.Error(t, err)
	require.False(t, counted)
	require.Zero(t, repository.calls)

	wantErr := repository.err
	counted, err = service.Record(context.Background(), uuid.New())
	require.ErrorIs(t, err, wantErr)
	require.False(t, counted)
	require.Equal(t, 1, repository.calls)
}

var _ ports.MaterialViewRepository = (*viewRepositoryStub)(nil)

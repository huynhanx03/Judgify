package usecase

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/mock/gomock"

	"github.com/huynhanx03/go-common/pkg/common/apperr"
	d "github.com/huynhanx03/go-common/pkg/dto"

	appcache "github.com/huynhanx03/judgify/internal/cache"
	"github.com/huynhanx03/judgify/internal/constant"
	cultivationDTO "github.com/huynhanx03/judgify/internal/cultivation/contract"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	"github.com/huynhanx03/judgify/internal/testutil"
	cultMocks "github.com/huynhanx03/judgify/internal/testutil/mocks"
)

func newRankTestEnv(t *testing.T) (*rankService, *cultMocks.MockRankRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := cultMocks.NewMockRankRepository(ctrl)
	caches := appcache.New(testutil.NewCache())
	svc := NewRankService(repo, caches.CultivationRank).(*rankService)
	return svc, repo
}

func TestFindRanks_Success(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	records := []*entity.Rank{{ID: testutil.ID(1), Name: "Bronze", MinRating: 0}}
	repo.EXPECT().Find(gomock.Any(), gomock.Any()).Return(&d.Paginated[*entity.Rank]{Records: &records, Pagination: d.CalculatePagination(1, 10, 1)}, nil)
	resp, err := svc.Find(context.Background(), &d.QueryOptions{})
	assert.NoError(t, err)
	assert.Len(t, *resp.Records, 1)
}

func TestFindRanks_NilRecords(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Find(gomock.Any(), gomock.Any()).Return(&d.Paginated[*entity.Rank]{Records: nil, Pagination: d.CalculatePagination(1, 10, 0)}, nil)
	resp, err := svc.Find(context.Background(), &d.QueryOptions{})
	assert.NoError(t, err)
	assert.Empty(t, *resp.Records)
}

func TestFindRanks_RepoError(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Find(gomock.Any(), gomock.Any()).Return(nil, apperr.New(apperr.CodeDatabaseError, "err", nil))
	resp, err := svc.Find(context.Background(), &d.QueryOptions{})
	assert.Nil(t, resp)
	assert.Error(t, err)
}

func TestGetRank_Success(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Get(gomock.Any(), testutil.ID(1)).Return(&entity.Rank{ID: testutil.ID(1), Name: "Bronze"}, nil)
	resp, err := svc.Get(context.Background(), testutil.ID(1))
	assert.NoError(t, err)
	assert.Equal(t, "Bronze", resp.Name)
}

func TestGetRankTraceNamesTheBusinessOperation(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	previousProvider := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
		otel.SetTracerProvider(previousProvider)
	})

	svc, repo := newRankTestEnv(t)
	rankID := testutil.ID(1)
	repo.EXPECT().Get(gomock.Any(), rankID).Return(&entity.Rank{ID: rankID, Name: "Bronze"}, nil)
	if _, err := svc.Get(context.Background(), rankID); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	for _, span := range exporter.GetSpans() {
		if span.Name != "cultivation.rank.get" {
			continue
		}
		for _, field := range span.Attributes {
			if string(field.Key) == "judgify.rank.id" && field.Value.AsString() == rankID.String() {
				return
			}
		}
	}
	t.Fatalf("trace did not identify the rank operation: %+v", exporter.GetSpans())
}

func TestGetRank_NotFound(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Get(gomock.Any(), testutil.ID(999)).Return(nil, apperr.New(apperr.CodeNotFound, "not found", nil))
	resp, err := svc.Get(context.Background(), testutil.ID(999))
	assert.Nil(t, resp)
	assert.Error(t, err)
}

func TestCreateRank_Success(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, e *entity.Rank) error { e.ID = testutil.ID(1); return nil })
	resp, err := svc.Create(context.Background(), &cultivationDTO.CreateRankCommand{Name: "Bronze", MinRating: 0})
	assert.NoError(t, err)
	assert.Equal(t, testutil.ID(1), resp.ID)
}

func TestCreateRank_RepoError(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(apperr.New(apperr.CodeDatabaseError, "err", nil))
	resp, err := svc.Create(context.Background(), &cultivationDTO.CreateRankCommand{Name: "X"})
	assert.Nil(t, resp)
	assert.Error(t, err)
}

func TestUpdateRank_Success(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Get(gomock.Any(), testutil.ID(1)).Return(&entity.Rank{ID: testutil.ID(1), Name: "Bronze", MinRating: 0}, nil)
	newMinRating := 1200
	repo.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, current *entity.Rank) error {
		assert.Equal(t, 1200, current.MinRating)
		return nil
	})
	resp, err := svc.Update(context.Background(), testutil.ID(1), &cultivationDTO.UpdateRankCommand{MinRating: &newMinRating})
	assert.NoError(t, err)
	assert.Equal(t, "Bronze", resp.Name, "translation identity remains immutable during catalog updates")
	assert.Equal(t, 1200, resp.MinRating)
}

func TestUpdateRank_NotFound(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Get(gomock.Any(), testutil.ID(999)).Return(nil, apperr.New(apperr.CodeNotFound, "not found", nil))
	resp, err := svc.Update(context.Background(), testutil.ID(999), &cultivationDTO.UpdateRankCommand{})
	assert.Nil(t, resp)
	assert.Error(t, err)
}

func TestUpdateRank_RepoError(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Get(gomock.Any(), testutil.ID(1)).Return(&entity.Rank{ID: testutil.ID(1)}, nil)
	repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(apperr.New(apperr.CodeDatabaseError, "err", nil))
	n := 1200
	resp, err := svc.Update(context.Background(), testutil.ID(1), &cultivationDTO.UpdateRankCommand{MinRating: &n})
	assert.Nil(t, resp)
	assert.Error(t, err)
}

func TestDeleteRank_Success(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Exists(gomock.Any(), testutil.ID(1)).Return(true, nil)
	repo.EXPECT().Delete(gomock.Any(), testutil.ID(1)).Return(nil)
	assert.NoError(t, svc.Delete(context.Background(), testutil.ID(1)))
}

func TestDeleteRank_NotFound(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Exists(gomock.Any(), testutil.ID(999)).Return(false, nil)
	err := svc.Delete(context.Background(), testutil.ID(999))
	assert.Error(t, err)
	appErr, _ := err.(*apperr.AppError)
	assert.Equal(t, apperr.CodeNotFound, appErr.Code)
	assert.Contains(t, appErr.Message, constant.CultivationObjRank)
}

func TestDeleteRank_ExistsError(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Exists(gomock.Any(), testutil.ID(1)).Return(false, apperr.New(apperr.CodeDatabaseError, "err", nil))
	assert.Error(t, svc.Delete(context.Background(), testutil.ID(1)))
}

func TestDeleteRank_DeleteError(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().Exists(gomock.Any(), testutil.ID(1)).Return(true, nil)
	repo.EXPECT().Delete(gomock.Any(), testutil.ID(1)).Return(apperr.New(apperr.CodeDatabaseError, "err", nil))
	assert.Error(t, svc.Delete(context.Background(), testutil.ID(1)))
}

func TestFindAllRanks_Success(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().FindAll(gomock.Any()).Return([]*entity.Rank{{ID: testutil.ID(1)}, {ID: testutil.ID(2)}}, nil)
	resp, err := svc.FindAll(context.Background())
	assert.NoError(t, err)
	assert.Len(t, resp, 2)
}

func TestFindAllRankTraceNamesTheBusinessOperation(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	previousProvider := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
		otel.SetTracerProvider(previousProvider)
	})

	svc, repo := newRankTestEnv(t)
	repo.EXPECT().FindAll(gomock.Any()).Return([]*entity.Rank{{ID: testutil.ID(1)}}, nil)
	if _, err := svc.FindAll(context.Background()); err != nil {
		t.Fatalf("FindAll() error = %v", err)
	}

	for _, span := range exporter.GetSpans() {
		if span.Name == "cultivation.rank.find_all" {
			return
		}
	}
	t.Fatalf("trace did not identify the rank list operation: %+v", exporter.GetSpans())
}

func TestFindAllRanks_RepoError(t *testing.T) {
	svc, repo := newRankTestEnv(t)
	repo.EXPECT().FindAll(gomock.Any()).Return(nil, apperr.New(apperr.CodeDatabaseError, "err", nil))
	resp, err := svc.FindAll(context.Background())
	assert.Nil(t, resp)
	assert.Error(t, err)
}

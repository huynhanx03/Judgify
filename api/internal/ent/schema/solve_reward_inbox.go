package schema

import (
	"entgo.io/ent"

	inboxent "github.com/huynhanx03/go-common/pkg/mq/inbox/ent"
)

// SolveRewardInbox stores committed delivery identities for the reward
// projection. It is global because JetStream message IDs are globally unique.
type SolveRewardInbox struct{ ent.Schema }

func (SolveRewardInbox) Mixin() []ent.Mixin {
	return []ent.Mixin{inboxent.Mixin{}}
}

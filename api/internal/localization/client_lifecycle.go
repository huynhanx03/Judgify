package localization

import (
	"context"
	"errors"

	"github.com/huynhanx03/go-common/pkg/i18n"
)

// ClientLifecycle closes translation clients after HTTP requests have drained.
type ClientLifecycle struct{ clients []*i18n.Client }

func NewClientLifecycle(clients ...*i18n.Client) *ClientLifecycle {
	return &ClientLifecycle{clients: clients}
}

func (*ClientLifecycle) Name() string { return "i18n-client" }

func (*ClientLifecycle) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (component *ClientLifecycle) Shutdown(context.Context) error {
	if component == nil {
		return nil
	}
	var failures []error
	for _, client := range component.clients {
		if client == nil {
			continue
		}
		if err := client.Close(); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

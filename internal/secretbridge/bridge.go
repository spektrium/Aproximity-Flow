package secretbridge

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/variables"
)

// Resolver adapts a provider store to the project secret issuer.
type Resolver struct {
	Store *secretprovider.Store
}

func binding(item variables.ExternalBinding) secretprovider.Binding {
	return secretprovider.Binding{ProviderID: item.ProviderID, MappingID: item.MappingID, Environment: item.Environment, Path: item.Path, Key: item.Key}
}

func wrap(err error) error {
	if err == nil {
		return nil
	}
	var typed *secretprovider.Error
	if errors.As(err, &typed) {
		return variables.ExternalFailure{Code: string(typed.Category), Message: secretprovider.PublicMessage(err)}
	}
	if errors.Is(err, secretprovider.ErrUnavailable) {
		return variables.ErrUnavailable
	}
	if errors.Is(err, secretprovider.ErrInvalid) {
		return variables.ErrInvalid
	}
	return err
}

func (r Resolver) ValidateBinding(ctx context.Context, projectID uuid.UUID, item variables.ExternalBinding) error {
	return wrap(r.Store.ValidateBinding(ctx, projectID, binding(item)))
}

func (r Resolver) ResolveBinding(ctx context.Context, projectID uuid.UUID, item variables.ExternalBinding) (string, error) {
	resolved, err := r.Store.ResolveBinding(ctx, projectID, binding(item))
	if err != nil {
		return "", wrap(err)
	}
	return resolved.Value, nil
}

func (r Resolver) CheckDelivery(ctx context.Context, attemptID uuid.UUID, name, value string) error {
	return wrap(r.Store.CheckDelivery(ctx, attemptID, name, value))
}

func (r Resolver) RememberMasks(attemptID uuid.UUID, values []string) {
	r.Store.RememberMasks(attemptID, values)
}

func (r Resolver) AttemptMasks(attemptID uuid.UUID) []string {
	return r.Store.AttemptMasks(attemptID)
}

func (r Resolver) DeliveryMasks(ctx context.Context, attemptID uuid.UUID) ([]string, error) {
	masks, err := r.Store.DeliveryMasks(ctx, attemptID)
	if err == nil {
		return masks, nil
	}
	var typed *secretprovider.Error
	if errors.As(err, &typed) && typed.Category == secretprovider.CategoryConflict {
		return nil, variables.ErrMasksGone
	}
	return nil, wrap(err)
}

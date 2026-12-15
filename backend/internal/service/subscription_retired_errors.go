package service

import infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"

// ErrInvalidInput is shared by pricing and group validation helpers.
var ErrInvalidInput = infraerrors.BadRequest("INVALID_INPUT", "invalid input")

// MaxValidityDays is the maximum allowed validity days for legacy subscription settings parsing.
const MaxValidityDays = 36500

package domain

import "errors"

// Repository errors.
var (
	ErrUserNotFound         = errors.New("user not found")
	ErrWorkspaceNotFound    = errors.New("workspace not found")
	ErrRegionNotFound       = errors.New("region not found")
	ErrSeedClusterNotFound  = errors.New("seed cluster not found")
	ErrRefreshTokenNotFound = errors.New("refresh token not found")
	ErrRefreshTokenExpired  = errors.New("refresh token expired")
)

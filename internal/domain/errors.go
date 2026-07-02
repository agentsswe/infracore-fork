package domain

import "errors"

// Repository errors.
var (
	ErrUserNotFound              = errors.New("user not found")
	ErrUserAlreadyExists         = errors.New("user already exists")
	ErrWorkspaceNotFound         = errors.New("workspace not found")
	ErrForbidden                 = errors.New("forbidden")
	ErrRegionNotFound            = errors.New("region not found")
	ErrRegionDisabled            = errors.New("region disabled")
	ErrSeedClusterNotFound       = errors.New("seed cluster not found")
	ErrClusterNotFound           = errors.New("cluster not found")
	ErrClusterVersionNotFound    = errors.New("cluster version not found")
	ErrClusterVersionUnavailable = errors.New("cluster version unavailable")
	ErrClusterPlanNotFound       = errors.New("cluster plan not found")
	ErrRefreshTokenNotFound      = errors.New("refresh token not found")
	ErrRefreshTokenExpired       = errors.New("refresh token expired")
	ErrInvalidCredentials        = errors.New("invalid credentials")
	ErrNoAvailablePorts          = errors.New("no ports available in range")
	ErrUnknownPortType           = errors.New("unknown port type")
	ErrInvalidPortRange          = errors.New("invalid port range")
	ErrScalingPolicyNotFound     = errors.New("scaling policy not found")
	ErrScalingPolicyAlreadyExists = errors.New("scaling policy already exists")
	ErrInvalidPodCIDR            = errors.New("pod CIDR not within allowed ranges")
	ErrInvalidServiceCIDR        = errors.New("service CIDR not within allowed ranges")
	ErrCIDRsOverlap              = errors.New("pod CIDR and service CIDR must not overlap")
)

// Placement errors.
var (
	ErrInsufficientCapacity = errors.New("insufficient capacity")
	ErrNoActiveSeeds        = errors.New("no active seeds available")
	ErrPlacementFailed      = errors.New("placement failed")
	ErrReconciliationFailed = errors.New("reconciliation failed")
)

// CAPI errors.
var (
	ErrCAPIApplierNotConfigured = errors.New("CAPI applier not configured")
	ErrNoWorkloadResources      = errors.New("no workload resources generated for cluster")
)
